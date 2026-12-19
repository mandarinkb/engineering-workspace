package workflowrun_test

import (
	"context"
	"errors"
	"testing"

	"bop/internal/domain/apperr"
	"bop/internal/domain/bot"
	"bop/internal/domain/workflow"
	memlogger "bop/internal/pkg/logger"
	"bop/internal/repository/memory"
	"bop/internal/usecase/jobregistry"
	"bop/internal/usecase/workflowrun"
)

// captureEngine จับ Workflow ที่ถูกสั่ง Start (method อื่นของ Engine เป็น nil ถ้าถูกเรียกจะ panic ซึ่งแปลว่า
// usecase เรียกสิ่งที่ test นี้ไม่คาดไว้)
type captureEngine struct {
	workflow.Engine
	started []workflow.Workflow
}

func (e *captureEngine) Start(_ context.Context, _ string, wf workflow.Workflow) (string, error) {
	e.started = append(e.started, wf)
	return "run-1", nil
}

func newRegistry(t *testing.T) *jobregistry.Service {
	t.Helper()
	svc := jobregistry.NewService(memory.NewJobDefinitionRepository(), func() []string { return []string{"http-status-checker"} })
	timeout := 300
	_, _, err := svc.Upsert(context.Background(), "send-report", jobregistry.Input{
		TaskQueue:             "report-queue",
		ConfigSchema:          []bot.ConfigField{{Key: "report_id", Label: "Report ID", Type: bot.ConfigFieldText, Required: true}},
		DefaultTimeoutSeconds: &timeout,
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestStart_ResolvesRegistryJobsBeforeStartingTheWorkflow(t *testing.T) {
	eng := &captureEngine{}
	svc := workflowrun.NewService(eng, memlogger.New(), workflowrun.WithStepResolver(newRegistry(t)))

	_, err := svc.Start(context.Background(), "wf", []workflow.Step{
		{BotName: "http-status-checker", Config: bot.Config{"url": "https://example.com"}},
		{BotName: "send-report", Config: bot.Config{"report_id": "r1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	steps := eng.started[0].Steps
	if steps[0].TaskQueue != "" {
		t.Errorf("a built-in bot step must stay local, got queue %q", steps[0].TaskQueue)
	}
	if steps[1].TaskQueue != "report-queue" || steps[1].TimeoutSeconds != 300 {
		t.Errorf("registry step = %+v, want queue and default timeout filled", steps[1])
	}
}

func TestStart_RejectsUnknownJobAndMissingConfigWithoutStarting(t *testing.T) {
	eng := &captureEngine{}
	svc := workflowrun.NewService(eng, memlogger.New(), workflowrun.WithStepResolver(newRegistry(t)))

	for name, steps := range map[string][]workflow.Step{
		"ไม่รู้จัก":  {{BotName: "ghost"}},
		"config ขาด": {{BotName: "send-report"}},
	} {
		_, err := svc.Start(context.Background(), "wf", steps)
		if !errors.Is(err, apperr.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if len(eng.started) != 0 {
		t.Errorf("no workflow may be started for a rejected request, got %d", len(eng.started))
	}
}

func TestStart_WithoutAResolverBehavesAsBefore(t *testing.T) {
	eng := &captureEngine{}
	svc := workflowrun.NewService(eng, memlogger.New())
	if _, err := svc.Start(context.Background(), "wf", []workflow.Step{{BotName: "anything"}}); err != nil {
		t.Fatalf("without a resolver nothing is validated against the registry, got %v", err)
	}
}

func TestStart_StepsWithAnExplicitQueueSkipTheRegistry(t *testing.T) {
	eng := &captureEngine{}
	svc := workflowrun.NewService(eng, memlogger.New(), workflowrun.WithStepResolver(newRegistry(t)))
	if _, err := svc.Start(context.Background(), "wf", []workflow.Step{{BotName: "remote-ping", TaskQueue: "external-job-queue"}}); err != nil {
		t.Fatalf("a step that names its own queue must keep working, got %v", err)
	}
	if eng.started[0].Steps[0].TaskQueue != "external-job-queue" {
		t.Errorf("queue changed: %+v", eng.started[0].Steps[0])
	}
}
