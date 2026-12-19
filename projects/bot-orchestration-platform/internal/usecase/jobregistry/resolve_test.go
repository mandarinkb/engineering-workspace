package jobregistry_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"bop/internal/domain/apperr"
	"bop/internal/domain/bot"
	"bop/internal/domain/workflow"
	"bop/internal/usecase/jobregistry"
)

func intp(n int) *int { return &n }

func registerReport(t *testing.T, svc *jobregistry.Service) {
	t.Helper()
	in := jobregistry.Input{
		TaskQueue: "report-queue",
		ConfigSchema: []bot.ConfigField{
			{Key: "report_id", Label: "Report ID", Type: bot.ConfigFieldText, Required: true},
			{Key: "note", Label: "Note", Type: bot.ConfigFieldText},
		},
		DefaultTimeoutSeconds: intp(300),
		DefaultMaxAttempts:    intp(5),
	}
	if _, _, err := svc.Upsert(context.Background(), "send-report", in); err != nil {
		t.Fatal(err)
	}
}

func TestResolveSteps_RegistryJobGetsQueueAndDefaults(t *testing.T) {
	svc, _ := newService()
	registerReport(t, svc)
	in := []workflow.Step{{BotName: "send-report", Config: bot.Config{"report_id": "r1"}}}

	out, err := svc.ResolveSteps(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	got := out[0]
	if got.TaskQueue != "report-queue" || got.TimeoutSeconds != 300 || got.MaxAttempts == nil || *got.MaxAttempts != 5 {
		t.Errorf("step = %+v, want queue and defaults filled", got)
	}
	if in[0].TaskQueue != "" || in[0].TimeoutSeconds != 0 || in[0].MaxAttempts != nil {
		t.Errorf("the input slice must not be modified, got %+v", in[0])
	}
}

func TestResolveSteps_ExplicitValuesOnTheStepWinOverDefaults(t *testing.T) {
	svc, _ := newService()
	registerReport(t, svc)
	in := []workflow.Step{{BotName: "send-report", Config: bot.Config{"report_id": "r1"}, TimeoutSeconds: 10, MaxAttempts: intp(1)}}

	out, err := svc.ResolveSteps(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if out[0].TimeoutSeconds != 10 || *out[0].MaxAttempts != 1 {
		t.Errorf("step = %+v, want the step's own timeout and attempts kept", out[0])
	}
}

func TestResolveSteps_LeavesBuiltInBotsAndExplicitDispatchAlone(t *testing.T) {
	svc, _ := newService() // ไม่มี Job ลงทะเบียนเลย
	in := []workflow.Step{
		{BotName: "http-status-checker", Config: bot.Config{"url": "https://example.com"}},
		{BotName: "anything-unregistered", TaskQueue: "my-own-queue"},
		{BotName: "k8s-thing", K8sJob: &workflow.K8sJobSpec{Image: "img"}},
		{K8sJob: &workflow.K8sJobSpec{Image: "img"}}, // bot_name ว่างได้ถ้าเป็น Kubernetes Job
	}
	out, err := svc.ResolveSteps(context.Background(), in)
	if err != nil {
		t.Fatalf("explicit dispatch and built-in bots must pass through, got %v", err)
	}
	for i := range in {
		if out[i].TaskQueue != in[i].TaskQueue || out[i].BotName != in[i].BotName {
			t.Errorf("step %d changed: %+v -> %+v", i, in[i], out[i])
		}
	}
}

func TestResolveSteps_RejectsUnknownJobAndMissingRequiredConfig(t *testing.T) {
	svc, _ := newService()
	registerReport(t, svc)
	tests := []struct {
		name    string
		steps   []workflow.Step
		mention string
	}{
		{"ไม่รู้จัก", []workflow.Step{{BotName: "ghost"}}, `unknown job "ghost"`},
		{"ไม่รู้จักใน step ที่สอง", []workflow.Step{{BotName: "http-status-checker"}, {BotName: "ghost"}}, "steps[1]"},
		{"bot_name ว่างและไม่ระบุปลายทาง", []workflow.Step{{}}, "bot_name"},
		{"ช่องบังคับขาด", []workflow.Step{{BotName: "send-report", Config: bot.Config{}}}, `"report_id"`},
		{"ช่องบังคับเป็นค่าว่าง", []workflow.Step{{BotName: "send-report", Config: bot.Config{"report_id": ""}}}, `"report_id"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.ResolveSteps(context.Background(), tt.steps)
			if !errors.Is(err, apperr.ErrInvalid) || !strings.Contains(err.Error(), tt.mention) {
				t.Fatalf("err = %v, want ErrInvalid mentioning %q", err, tt.mention)
			}
		})
	}
}

func TestResolveSteps_ExtraConfigKeysAreAllowed(t *testing.T) {
	svc, _ := newService()
	registerReport(t, svc)
	_, err := svc.ResolveSteps(context.Background(), []workflow.Step{{BotName: "send-report", Config: bot.Config{"report_id": "r", "extra": "x"}}})
	if err != nil {
		t.Fatalf("keys outside the schema should be passed through, got %v", err)
	}
}
