package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	apihttp "bop/internal/adapter/http"
	"bop/internal/adapter/worker"
	"bop/internal/domain/workflow"
	"bop/internal/external/temporal"
	memlogger "bop/internal/pkg/logger"
	"bop/internal/repository/memory"
	authuc "bop/internal/usecase/auth"
	jobuc "bop/internal/usecase/job"
	"bop/internal/usecase/jobregistry"
	scheduleuc "bop/internal/usecase/schedule"
	workflowrunuc "bop/internal/usecase/workflowrun"
)

type recordingEngine struct {
	workflow.Engine
	started []workflow.Workflow
	ids     []string
}

func (e *recordingEngine) Start(_ context.Context, id string, wf workflow.Workflow) (string, error) {
	e.started = append(e.started, wf)
	e.ids = append(e.ids, id)
	return "run-1", nil
}

// newRunnableRegistryServer ประกอบ server ที่ทะเบียน Job ถูกใช้ตอนสั่งรันจริง (resolver ต่อเข้ากับ workflowrun
// และ schedule) โดยใช้ engine ปลอมที่จับ workflow ที่ถูก Start
func newRunnableRegistryServer(t *testing.T, regOpts ...jobregistry.Option) (*httptest.Server, *recordingEngine) {
	t.Helper()
	repo := memory.NewJobRepository()
	log := memlogger.New()
	pool := worker.NewPool(2, 5*time.Second, repo, log)
	pool.Register(stubBot{})
	reg := jobregistry.NewService(memory.NewJobDefinitionRepository(), func() []string { return []string{"stub-bot"} }, regOpts...)
	eng := &recordingEngine{}
	auth := authuc.NewService([]byte(testSecret), testUsername, testPassword)
	srv := apihttp.NewServer(
		jobuc.NewService(repo, pool, log),
		workflowrunuc.NewService(eng, log, workflowrunuc.WithStepResolver(reg)),
		scheduleuc.NewService(temporal.NewScheduler(nil), scheduleuc.WithStepResolver(reg)),
		auth,
		apihttp.WithJobRegistry(reg),
	)
	ts := httptest.NewServer(withSession(t, auth, srv))
	t.Cleanup(ts.Close)
	return ts, eng
}

func TestRunJobDefinition_StartsAOneStepRunOnTheJobsQueue(t *testing.T) {
	ts, eng := newRunnableRegistryServer(t)
	if status, body := do(t, http.MethodPut, ts.URL+"/job-definitions/send-report", validBody); status != http.StatusCreated {
		t.Fatalf("register = %d %s", status, body)
	}

	status, body := do(t, http.MethodPost, ts.URL+"/job-definitions/send-report/runs", `{"config":{"report_id":"r1"},"max_attempts":2}`)
	if status != http.StatusAccepted {
		t.Fatalf("run = %d %s, want 202", status, body)
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(body), &out); err != nil || out["workflow_id"] == "" || out["run_id"] != "run-1" {
		t.Fatalf("body = %s (err %v), want workflow_id and run_id", body, err)
	}
	if !strings.HasPrefix(eng.ids[0], "send-report-") {
		t.Errorf("workflow id %q should start with the job name", eng.ids[0])
	}
	if len(eng.started) != 1 || len(eng.started[0].Steps) != 1 {
		t.Fatalf("started = %+v, want exactly one workflow with one step", eng.started)
	}
	step := eng.started[0].Steps[0]
	if step.BotName != "send-report" || step.TaskQueue != "report-queue" || step.TimeoutSeconds != 300 ||
		step.MaxAttempts == nil || *step.MaxAttempts != 2 || step.Config["report_id"] != "r1" {
		t.Errorf("step = %+v, want the job's queue, its default timeout, the request's attempts and config", step)
	}
}

func TestRunJobDefinition_ErrorCases(t *testing.T) {
	ts, eng := newRunnableRegistryServer(t)
	do(t, http.MethodPut, ts.URL+"/job-definitions/send-report", validBody)

	if status, _ := do(t, http.MethodPost, ts.URL+"/job-definitions/ghost/runs", `{}`); status != http.StatusNotFound {
		t.Errorf("unknown job = %d, want 404", status)
	}
	if status, body := do(t, http.MethodPost, ts.URL+"/job-definitions/send-report/runs", `{"config":{}}`); status != http.StatusBadRequest || !strings.Contains(body, "report_id") {
		t.Errorf("missing required config = %d %s, want 400 naming the field", status, body)
	}
	if status, _ := do(t, http.MethodPost, ts.URL+"/job-definitions/send-report/runs", `not json`); status != http.StatusBadRequest {
		t.Errorf("bad JSON = %d, want 400", status)
	}
	if status, _ := do(t, http.MethodPost, ts.URL+"/job-definitions/send-report/runs", `{"config":{"report_id":"r"},"timeout_seconds":-5}`); status != http.StatusBadRequest {
		t.Errorf("negative timeout = %d, want 400", status)
	}
	if len(eng.started) != 0 {
		t.Errorf("no workflow may start for a rejected request, got %d", len(eng.started))
	}
}

func TestScheduleAndRunEndpointsUseTheRegistryResolver(t *testing.T) {
	ts, eng := newRunnableRegistryServer(t)
	do(t, http.MethodPut, ts.URL+"/job-definitions/send-report", validBody)

	// POST /workflow-runs ที่อ้างชื่อ Job ในทะเบียนตรงๆ ก็ถูกแปลงเหมือนกัน
	status, body := do(t, http.MethodPost, ts.URL+"/workflow-runs", `{"workflow_name":"wf","steps":[{"bot_name":"send-report","config":{"report_id":"r"}}]}`)
	if status != http.StatusAccepted {
		t.Fatalf("POST /workflow-runs = %d %s", status, body)
	}
	if eng.started[0].Steps[0].TaskQueue != "report-queue" {
		t.Errorf("step = %+v, want the registry queue", eng.started[0].Steps[0])
	}
	// ชื่อที่ไม่รู้จัก = 400 แทนที่จะปล่อยให้ Run ค้าง
	if status, _ = do(t, http.MethodPost, ts.URL+"/workflow-runs", `{"workflow_name":"wf","steps":[{"bot_name":"ghost"}]}`); status != http.StatusBadRequest {
		t.Errorf("unknown job via POST /workflow-runs = %d, want 400", status)
	}
	// Schedule: ชื่อที่ไม่รู้จักถูกปฏิเสธก่อนแตะ scheduler (ซึ่งเป็น nil client ในเทสต์นี้)
	if status, _ = do(t, http.MethodPost, ts.URL+"/schedules", `{"id":"s1","workflow_name":"wf","steps":[{"bot_name":"ghost"}],"spec":{"interval_seconds":60}}`); status != http.StatusBadRequest {
		t.Errorf("unknown job via POST /schedules = %d, want 400", status)
	}
}

type queueProbe map[string]int

func (p queueProbe) PollerCount(_ context.Context, queue string) (int, error) { return p[queue], nil }

func TestJobDefinitions_ReportWorkersOnline(t *testing.T) {
	ts, _ := newRunnableRegistryServer(t, jobregistry.WithWorkerProbe(queueProbe{"report-queue": 2}))
	do(t, http.MethodPut, ts.URL+"/job-definitions/send-report", validBody)

	status, body := do(t, http.MethodGet, ts.URL+"/job-definitions/send-report", "")
	if status != http.StatusOK || !strings.Contains(body, `"workers_online":2`) {
		t.Fatalf("get = %d %s, want workers_online 2", status, body)
	}
	status, body = do(t, http.MethodGet, ts.URL+"/job-definitions", "")
	if status != http.StatusOK || !strings.Contains(body, `"workers_online":2`) {
		t.Fatalf("list = %d %s, want workers_online 2", status, body)
	}
}

func TestJobDefinitions_WorkersOnlineIsNullWhenUnknown(t *testing.T) {
	ts, _ := newRunnableRegistryServer(t) // ไม่มีตัวถาม
	do(t, http.MethodPut, ts.URL+"/job-definitions/send-report", validBody)
	_, body := do(t, http.MethodGet, ts.URL+"/job-definitions/send-report", "")
	if !strings.Contains(body, `"workers_online":null`) {
		t.Errorf("body = %s, want workers_online null", body)
	}
}

func TestRunJobDefinition_RefusesWhenNoWorkerIsPollingUnlessForced(t *testing.T) {
	ts, eng := newRunnableRegistryServer(t, jobregistry.WithWorkerProbe(queueProbe{"report-queue": 0}))
	do(t, http.MethodPut, ts.URL+"/job-definitions/send-report", validBody)
	runBody := `{"config":{"report_id":"r1"}}`

	status, body := do(t, http.MethodPost, ts.URL+"/job-definitions/send-report/runs", runBody)
	if status != http.StatusConflict || !strings.Contains(body, "report-queue") {
		t.Fatalf("no worker = %d %s, want 409 naming the queue", status, body)
	}
	if len(eng.started) != 0 {
		t.Fatalf("a refused run must not start a workflow")
	}

	status, body = do(t, http.MethodPost, ts.URL+"/job-definitions/send-report/runs?force=true", runBody)
	if status != http.StatusAccepted {
		t.Fatalf("forced run = %d %s, want 202", status, body)
	}
	if len(eng.started) != 1 {
		t.Errorf("the forced run should start one workflow, got %d", len(eng.started))
	}
}

func TestRunJobDefinition_NotBlockedWhenAvailabilityIsUnknownOrWorkersExist(t *testing.T) {
	for name, probe := range map[string]queueProbe{"มี worker": {"report-queue": 1}} {
		ts, eng := newRunnableRegistryServer(t, jobregistry.WithWorkerProbe(probe))
		do(t, http.MethodPut, ts.URL+"/job-definitions/send-report", validBody)
		if status, body := do(t, http.MethodPost, ts.URL+"/job-definitions/send-report/runs", `{"config":{"report_id":"r1"}}`); status != http.StatusAccepted {
			t.Errorf("%s: run = %d %s, want 202", name, status, body)
		}
		if len(eng.started) != 1 {
			t.Errorf("%s: want one started workflow", name)
		}
	}
	ts, eng := newRunnableRegistryServer(t) // ไม่ทราบสถานะ
	do(t, http.MethodPut, ts.URL+"/job-definitions/send-report", validBody)
	if status, _ := do(t, http.MethodPost, ts.URL+"/job-definitions/send-report/runs", `{"config":{"report_id":"r1"}}`); status != http.StatusAccepted || len(eng.started) != 1 {
		t.Errorf("unknown availability must not block the run (status %d, started %d)", status, len(eng.started))
	}
}
