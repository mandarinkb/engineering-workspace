package schedule_test

import (
	"context"
	"errors"
	"testing"

	"bop/internal/domain/apperr"
	"bop/internal/domain/bot"
	"bop/internal/domain/schedule"
	"bop/internal/domain/workflow"
	"bop/internal/repository/memory"
	"bop/internal/usecase/jobregistry"
	scheduleuc "bop/internal/usecase/schedule"
)

// captureScheduler จับ Workflow ที่ส่งเข้า Create/Update และตอบ Describe ด้วย Workflow ที่เก็บล่าสุด
type captureScheduler struct {
	schedule.Scheduler
	created, updated []workflow.Workflow
	stored           []workflow.Step
}

func (c *captureScheduler) Create(_ context.Context, _ string, _ schedule.Spec, _ schedule.Policy, wf workflow.Workflow) error {
	c.created = append(c.created, wf)
	c.stored = wf.Steps
	return nil
}

func (c *captureScheduler) Update(_ context.Context, _ string, _ schedule.Spec, _ schedule.Policy, wf workflow.Workflow) error {
	c.updated = append(c.updated, wf)
	c.stored = wf.Steps
	return nil
}

func (c *captureScheduler) Describe(context.Context, string) (*schedule.Detail, error) {
	return &schedule.Detail{Steps: c.stored}, nil
}

func registry(t *testing.T) *jobregistry.Service {
	t.Helper()
	svc := jobregistry.NewService(memory.NewJobDefinitionRepository(), func() []string { return []string{"http-status-checker"} })
	_, _, err := svc.Upsert(context.Background(), "send-report", jobregistry.Input{
		TaskQueue:    "report-queue",
		ConfigSchema: []bot.ConfigField{{Key: "report_id", Label: "Report ID", Type: bot.ConfigFieldText, Required: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func input(steps ...workflow.Step) scheduleuc.Input {
	interval := int64(3600)
	return scheduleuc.Input{WorkflowName: "wf", Steps: steps, Spec: schedule.Spec{IntervalSeconds: &interval}}
}

func TestCreateAndUpdate_ResolveRegistryJobsAndSnapshotThem(t *testing.T) {
	sch := &captureScheduler{}
	svc := scheduleuc.NewService(sch, scheduleuc.WithStepResolver(registry(t)))
	step := workflow.Step{BotName: "send-report", Config: bot.Config{"report_id": "r1"}}

	detail, err := svc.Create(context.Background(), "s1", input(step))
	if err != nil {
		t.Fatal(err)
	}
	if sch.created[0].Steps[0].TaskQueue != "report-queue" {
		t.Errorf("created step = %+v, want the registry queue filled in", sch.created[0].Steps[0])
	}
	if detail.Steps[0].TaskQueue != "report-queue" {
		t.Errorf("describe must show the stored (resolved) queue, got %+v", detail.Steps[0])
	}

	if _, err := svc.Update(context.Background(), "s1", input(step)); err != nil {
		t.Fatal(err)
	}
	if sch.updated[0].Steps[0].TaskQueue != "report-queue" {
		t.Errorf("updated step = %+v, want the registry queue filled in", sch.updated[0].Steps[0])
	}
}

func TestCreateAndUpdate_RejectUnknownJobWithoutTouchingTheScheduler(t *testing.T) {
	sch := &captureScheduler{}
	svc := scheduleuc.NewService(sch, scheduleuc.WithStepResolver(registry(t)))
	ghost := workflow.Step{BotName: "ghost"}

	if _, err := svc.Create(context.Background(), "s1", input(ghost)); !errors.Is(err, apperr.ErrInvalid) {
		t.Errorf("Create err = %v, want ErrInvalid", err)
	}
	if _, err := svc.Update(context.Background(), "s1", input(ghost)); !errors.Is(err, apperr.ErrInvalid) {
		t.Errorf("Update err = %v, want ErrInvalid", err)
	}
	if len(sch.created)+len(sch.updated) != 0 {
		t.Errorf("the scheduler must not be called for a rejected request")
	}
}

func TestCreate_ExplicitQueueAndBuiltInBotsKeepWorkingAndNoResolverMeansNoChange(t *testing.T) {
	sch := &captureScheduler{}
	withResolver := scheduleuc.NewService(sch, scheduleuc.WithStepResolver(registry(t)))
	if _, err := withResolver.Create(context.Background(), "s1", input(
		workflow.Step{BotName: "http-status-checker", Config: bot.Config{"url": "https://example.com"}},
		workflow.Step{BotName: "remote-ping", TaskQueue: "external-job-queue"},
	)); err != nil {
		t.Fatalf("built-in and explicit-queue steps must pass, got %v", err)
	}

	plain := scheduleuc.NewService(&captureScheduler{})
	if _, err := plain.Create(context.Background(), "s2", input(workflow.Step{BotName: "ghost"})); err != nil {
		t.Fatalf("without a resolver nothing is checked against the registry, got %v", err)
	}
}
