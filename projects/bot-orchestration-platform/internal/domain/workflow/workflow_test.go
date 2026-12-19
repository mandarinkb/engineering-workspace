package workflow_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"bop/internal/domain/bot"
	"bop/internal/domain/workflow"
)

func TestStepClone_DoesNotShareK8sJob(t *testing.T) {
	orig := workflow.Step{
		BotName: "b",
		Config:  bot.Config{"url": "a"},
		K8sJob: &workflow.K8sJobSpec{
			Image:   "img",
			Command: []string{"run"},
			Args:    []string{"--x"},
			Env:     map[string]string{"K": "v"},
		},
	}

	cp := orig.Clone()
	cp.Config["url"] = "changed"
	cp.K8sJob.Image = "changed"
	cp.K8sJob.Command[0] = "changed"
	cp.K8sJob.Args[0] = "changed"
	cp.K8sJob.Env["K"] = "changed"

	if orig.Config["url"] != "a" || orig.K8sJob.Image != "img" || orig.K8sJob.Command[0] != "run" ||
		orig.K8sJob.Args[0] != "--x" || orig.K8sJob.Env["K"] != "v" {
		t.Errorf("original step changed through clone: %+v %+v", orig, *orig.K8sJob)
	}
}

func TestStepClone_DoesNotShareMaxAttempts(t *testing.T) {
	n := 3
	orig := workflow.Step{BotName: "b", MaxAttempts: &n}

	cp := orig.Clone()
	*cp.MaxAttempts = 7

	if *orig.MaxAttempts != 3 {
		t.Errorf("original MaxAttempts changed through clone: %d", *orig.MaxAttempts)
	}
}

func TestStepClone_DoesNotShareDependsOn(t *testing.T) {
	orig := workflow.Step{BotName: "b", DependsOn: []int{0, 1}}

	cp := orig.Clone()
	cp.DependsOn[0] = 9

	if orig.DependsOn[0] != 0 {
		t.Errorf("original DependsOn changed through clone: %v", orig.DependsOn)
	}
}

func TestStep_DependsOnJSONRoundTrip(t *testing.T) {
	in := `[{"bot_name":"a"},{"bot_name":"b","depends_on":[0]}]`
	var steps []workflow.Step
	if err := json.Unmarshal([]byte(in), &steps); err != nil {
		t.Fatal(err)
	}
	if steps[0].DependsOn != nil || len(steps[1].DependsOn) != 1 || steps[1].DependsOn[0] != 0 {
		t.Fatalf("unexpected depends_on: %+v", steps)
	}
	out, err := json.Marshal(steps)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"depends_on":null`) || strings.Count(string(out), "depends_on") != 1 {
		t.Errorf("depends_on must be omitted when empty, got %s", out)
	}
}

func steps(deps ...[]int) []workflow.Step {
	out := make([]workflow.Step, len(deps))
	for i, d := range deps {
		out[i] = workflow.Step{BotName: "b", DependsOn: d}
	}
	return out
}

func TestValidateSteps_DependsOn(t *testing.T) {
	tests := []struct {
		name    string
		steps   []workflow.Step
		wantErr string // ว่าง = ต้องผ่าน, ไม่ว่าง = ต้องมีข้อความนี้ใน error
	}{
		{"ไม่มี depends_on เลย = โหมดเดิม", steps(nil, nil, nil), ""},
		{"ผังตัวอย่าง 5 step", steps(nil, []int{0}, []int{0}, []int{1}, []int{2}), ""},
		{"join: รอสอง step", steps(nil, []int{0}, []int{0}, []int{1, 2}), ""},
		{"โหมดชัดเจน: step ที่ไม่ระบุคือ root", steps(nil, []int{0}, nil), ""},
		{"ชี้ตัวเอง", steps(nil, []int{1}), "steps[1].depends_on"},
		{"ชี้ไปข้างหน้า", steps(nil, []int{2}, []int{0}), "steps[1].depends_on"},
		{"step แรกรอ step อื่น", steps([]int{1}, nil), "steps[0].depends_on"},
		{"ติดลบ", steps(nil, []int{-1}), "steps[1].depends_on"},
		{"ซ้ำ", steps(nil, []int{0, 0}), "steps[1].depends_on"},
		{"index เกินจำนวน step", steps(nil, []int{5}), "steps[1].depends_on"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := workflow.ValidateSteps(tt.steps)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("want no error, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("want error containing %q, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestResolveDependencies(t *testing.T) {
	t.Run("โหมดเดิม: แต่ละ step รอ step ก่อนหน้า", func(t *testing.T) {
		got := workflow.ResolveDependencies(steps(nil, nil, nil))
		want := [][]int{nil, {0}, {1}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v want %v", got, want)
		}
	})
	t.Run("โหมดชัดเจน: ใช้ depends_on ตามที่ระบุ step ที่ไม่ระบุเป็น root", func(t *testing.T) {
		got := workflow.ResolveDependencies(steps(nil, []int{0}, []int{0}, []int{1}, []int{2}))
		want := [][]int{nil, {0}, {0}, {1}, {2}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v want %v", got, want)
		}
	})
	t.Run("โหมดชัดเจน: root หลายตัว", func(t *testing.T) {
		got := workflow.ResolveDependencies(steps(nil, []int{0}, nil))
		want := [][]int{nil, {0}, nil}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v want %v", got, want)
		}
	})
	t.Run("ไม่มี step", func(t *testing.T) {
		if got := workflow.ResolveDependencies(nil); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
}

func TestStepResult_JSONShape(t *testing.T) {
	cause := 1
	out, err := json.Marshal(workflow.StepResult{
		StepIndex: 3, BotName: "b", Status: workflow.StatusSkipped, DependsOn: []int{1}, SkippedBecause: &cause,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"status":"skipped"`, `"depends_on":[1]`, `"skipped_because":1`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
}

func TestStepResult_OldResultsWithoutStatusStillDecode(t *testing.T) {
	var r workflow.StepResult
	if err := json.Unmarshal([]byte(`{"step_index":0,"bot_name":"b","summary":"ok"}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.Status != "" || r.DependsOn != nil || r.SkippedBecause != nil {
		t.Errorf("old result should decode with empty new fields, got %+v", r)
	}
}
