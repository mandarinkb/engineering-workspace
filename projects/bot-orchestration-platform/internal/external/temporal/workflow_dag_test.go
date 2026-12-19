package temporal_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/testsuite"

	"bop/internal/domain/bot"
	"bop/internal/domain/workflow"
	"bop/internal/external/temporal"
	memlogger "bop/internal/pkg/logger"
)

// ชุดทดสอบของ Step Dependency (docs/specs/step-dependencies.md ticket 02/03) — ผังตัวอย่าง:
//
//	        ┌─ s1 ─ s3
//	s0 ─────┤
//	        └─ s2 ─ s4
//
// Step ใช้ BotName "s0".."s4" ต่างกันเพื่อ mock เป็นรายตัวได้ (activity ได้ workflow.Step เป็น argument)

func dagSteps() []workflow.Step {
	return []workflow.Step{
		{BotName: "s0"},
		{BotName: "s1", DependsOn: []int{0}},
		{BotName: "s2", DependsOn: []int{0}},
		{BotName: "s3", DependsOn: []int{1}},
		{BotName: "s4", DependsOn: []int{2}},
	}
}

func stepNamed(name string) interface{} {
	return mock.MatchedBy(func(s workflow.Step) bool { return s.BotName == name })
}

func TestExecuteDAG_AllStepsSucceedAndIndependentBranchesRunInParallel(t *testing.T) {
	env := newTestEnv(t)

	// s1 และ s2 ต้อง "กำลังรันพร้อมกัน": แต่ละตัวประกาศว่าเริ่มแล้วและรอให้อีกตัวเริ่มก่อนจึงจบ
	// ถ้าตัวรันเป็นสายตรง ตัวแรกจะรอตัวที่สองที่ไม่มีวันเริ่มจนหมดเวลา แล้ว step ล้มเหลว
	started := map[string]chan struct{}{"s1": make(chan struct{}), "s2": make(chan struct{})}
	var once sync.Map
	rendezvous := func(self, other string) func(mock.Arguments) {
		return func(mock.Arguments) {
			if _, loaded := once.LoadOrStore(self, true); !loaded {
				close(started[self])
			}
			select {
			case <-started[other]:
			case <-time.After(3 * time.Second):
				panic(self + " ไม่เห็น " + other + " เริ่มพร้อมกัน: ไม่ได้รันขนาน")
			}
		}
	}
	for _, n := range []string{"s0", "s3", "s4"} {
		env.OnActivity(temporal.ActivityName, mock.Anything, stepNamed(n), mock.Anything).Return("ok-"+n, nil).Once()
	}
	env.OnActivity(temporal.ActivityName, mock.Anything, stepNamed("s1"), mock.Anything).Run(rendezvous("s1", "s2")).Return("ok-s1", nil).Once()
	env.OnActivity(temporal.ActivityName, mock.Anything, stepNamed("s2"), mock.Anything).Run(rendezvous("s2", "s1")).Return("ok-s2", nil).Once()

	env.ExecuteWorkflow(temporal.Execute, workflow.Workflow{Name: "dag", Steps: dagSteps()})

	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	var results []workflow.StepResult
	if err := env.GetWorkflowResult(&results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 5 {
		t.Fatalf("want 5 results, got %d", len(results))
	}
	for i, r := range results {
		if r.StepIndex != i || r.Status != workflow.StatusSucceeded || r.Summary != "ok-s"+string(rune('0'+i)) {
			t.Errorf("result %d = %+v", i, r)
		}
	}
	if got := results[3].DependsOn; len(got) != 1 || got[0] != 1 {
		t.Errorf("results[3].DependsOn = %v, want [1]", got)
	}
}

func TestExecuteDAG_FailedStepSkipsOnlyItsDependents(t *testing.T) {
	env := newTestEnv(t)
	for _, n := range []string{"s0", "s2", "s4"} {
		env.OnActivity(temporal.ActivityName, mock.Anything, stepNamed(n), mock.Anything).Return("ok-"+n, nil).Once()
	}
	env.OnActivity(temporal.ActivityName, mock.Anything, stepNamed("s1"), mock.Anything).
		Return("", errors.New("boom")).Times(3) // ครบ 3 Attempt แล้วกลายเป็น Failed Step
	// s3 รอ s1 ที่ล้มเหลว: ไม่มี mock = ถ้าถูกเรียก testsuite จะ panic

	env.ExecuteWorkflow(temporal.Execute, workflow.Workflow{Name: "dag", Steps: dagSteps()})

	if err := env.GetWorkflowError(); err == nil {
		t.Fatal("expected the run to fail because step 1 failed")
	}
	var results []workflow.StepResult
	val, err := env.QueryWorkflow("steps")
	if err != nil {
		t.Fatal(err)
	}
	if err := val.Get(&results); err != nil {
		t.Fatal(err)
	}
	want := []string{workflow.StatusSucceeded, workflow.StatusFailed, workflow.StatusSucceeded, workflow.StatusSkipped, workflow.StatusSucceeded}
	if len(results) != len(want) {
		t.Fatalf("want %d results, got %d: %+v", len(want), len(results), results)
	}
	for i, w := range want {
		if results[i].Status != w {
			t.Errorf("step %d status = %q, want %q (%+v)", i, results[i].Status, w, results[i])
		}
	}
	if results[1].Error == "" {
		t.Error("failed step should carry its error")
	}
	if results[3].SkippedBecause == nil || *results[3].SkippedBecause != 1 {
		t.Errorf("step 3 should be skipped because of step 1, got %+v", results[3])
	}
	env.AssertExpectations(t)
}

func TestExecuteDAG_SkipCascadesAndJoinWaitsForAllDependencies(t *testing.T) {
	env := newTestEnv(t)
	steps := []workflow.Step{
		{BotName: "s0"},
		{BotName: "s1", DependsOn: []int{0}},
		{BotName: "s2", DependsOn: []int{0}},
		{BotName: "s3", DependsOn: []int{1}},    // สายที่ s1 ล้ม -> ถูกข้าม
		{BotName: "s4", DependsOn: []int{3}},    // ลามต่อจาก s3 ที่ถูกข้าม
		{BotName: "s5", DependsOn: []int{2, 1}}, // join: s1 ล้ม -> ถูกข้ามแม้ s2 สำเร็จ
	}
	env.OnActivity(temporal.ActivityName, mock.Anything, stepNamed("s0"), mock.Anything).Return("ok", nil).Once()
	env.OnActivity(temporal.ActivityName, mock.Anything, stepNamed("s2"), mock.Anything).Return("ok", nil).Once()
	env.OnActivity(temporal.ActivityName, mock.Anything, stepNamed("s1"), mock.Anything).Return("", errors.New("boom")).Times(3)

	env.ExecuteWorkflow(temporal.Execute, workflow.Workflow{Name: "dag", Steps: steps})

	if err := env.GetWorkflowError(); err == nil {
		t.Fatal("expected failure")
	}
	var results []workflow.StepResult
	val, _ := env.QueryWorkflow("steps")
	if err := val.Get(&results); err != nil {
		t.Fatal(err)
	}
	want := []string{workflow.StatusSucceeded, workflow.StatusFailed, workflow.StatusSucceeded, workflow.StatusSkipped, workflow.StatusSkipped, workflow.StatusSkipped}
	for i, w := range want {
		if results[i].Status != w {
			t.Errorf("step %d status = %q, want %q", i, results[i].Status, w)
		}
	}
	// ต้นเหตุของการข้ามชี้กลับไปที่ Step ที่ล้มเหลวจริง (1) ไม่ใช่ Step ที่ถูกข้ามด้วยกัน
	for _, i := range []int{3, 4, 5} {
		if results[i].SkippedBecause == nil || *results[i].SkippedBecause != 1 {
			t.Errorf("step %d SkippedBecause = %v, want 1", i, results[i].SkippedBecause)
		}
	}
	env.AssertExpectations(t)
}

func TestExecuteDAG_RootsOnlyStartTogether(t *testing.T) {
	env := newTestEnv(t)
	steps := []workflow.Step{{BotName: "s0"}, {BotName: "s1", DependsOn: []int{0}}, {BotName: "s2"}}
	for _, n := range []string{"s0", "s1", "s2"} {
		env.OnActivity(temporal.ActivityName, mock.Anything, stepNamed(n), mock.Anything).Return("ok", nil).Once()
	}
	env.ExecuteWorkflow(temporal.Execute, workflow.Workflow{Name: "roots", Steps: steps})
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	env.AssertExpectations(t)
}

// TestExecuteDAG_ParallelStepsKeepSeparateLogs รัน Activities.RunStep จริงกับผังที่มีสองสายขนาน เพื่อ
// พิสูจน์ว่า log ของแต่ละ Step ผูกกับลำดับ Step ของตัวเองและไม่ปนกันแม้รันพร้อมกัน (log เก็บตาม
// workflow ID + ลำดับ Step + Attempt) และ Step ที่ล้มเหลวมี log ของทุก Attempt
func TestExecuteDAG_ParallelStepsKeepSeparateLogs(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(temporal.Execute)
	stepLogs := memlogger.New()
	activities := temporal.NewActivities(stepLogs)
	activities.Register(&stubBot{name: "ok-bot", result: bot.Result{Summary: "ok"}})
	activities.Register(&stubBot{name: "fail-bot", err: errors.New("connection refused")})
	env.RegisterActivityWithOptions(activities.RunStep, activity.RegisterOptions{Name: temporal.ActivityName})

	env.SetStartWorkflowOptions(client.StartWorkflowOptions{ID: "wf-dag-logs"})
	env.ExecuteWorkflow(temporal.Execute, workflow.Workflow{
		Name: "branches",
		Steps: []workflow.Step{
			{BotName: "ok-bot"},
			{BotName: "fail-bot", DependsOn: []int{0}},
			{BotName: "ok-bot", DependsOn: []int{0}},
		},
	})
	if err := env.GetWorkflowError(); err == nil {
		t.Fatal("expected the run to fail because step 1 failed")
	}

	messages := func(stepIndex int) []string {
		t.Helper()
		lines, err := stepLogs.StepHistory(context.Background(), "wf-dag-logs", stepIndex)
		if err != nil {
			t.Fatalf("StepHistory(%d): %v", stepIndex, err)
		}
		var out []string
		for _, l := range lines {
			out = append(out, l.Message)
		}
		return out
	}
	if got, want := messages(0), []string{"stub bot running"}; !slices.Equal(got, want) {
		t.Errorf("step 0 logs = %v, want %v", got, want)
	}
	if got, want := messages(2), []string{"stub bot running"}; !slices.Equal(got, want) {
		t.Errorf("step 2 logs = %v, want %v (the failing branch must not leak into it)", got, want)
	}
	wantFailing := []string{"stub bot running", "connection refused", "stub bot running", "connection refused", "stub bot running", "connection refused"}
	if got := messages(1); !slices.Equal(got, wantFailing) {
		t.Errorf("step 1 logs = %v, want %v", got, wantFailing)
	}
}
