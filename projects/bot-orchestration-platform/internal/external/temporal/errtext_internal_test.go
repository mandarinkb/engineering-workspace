package temporal

import (
	"testing"

	wfdomain "bop/internal/domain/workflow"
)

func TestHumanizeError(t *testing.T) {
	const activityPrefix = "activity error (type: RunStep, scheduledEventID: 11, startedEventID: 12, identity: 1@0699e7772006@): "
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			"ตัดหัวข้อของ activity และท้ายที่เป็นข้อมูลภายในของ Temporal",
			activityPrefix + `Get "http://127.0.0.1:1/": dial tcp 127.0.0.1:1: connect: connection refused (type: wrapError, retryable: true)`,
			`Get "http://127.0.0.1:1/": dial tcp 127.0.0.1:1: connect: connection refused`,
		},
		{
			"error ซ้อน (ApplicationError ที่มีสาเหตุ) เก็บทั้งข้อความและสาเหตุ",
			activityPrefix + `config error (type: ConfigError, retryable: false): missing required config key "url"`,
			`config error: missing required config key "url"`,
		},
		{
			"ของ Kubernetes Job",
			"activity error (type: RunKubernetesJob, scheduledEventID: 5, startedEventID: 6, identity: 1@w@): job failed (type: errorString, retryable: true)",
			"job failed",
		},
		{
			"timeout ไม่มีส่วน retryable เก็บข้อความไว้",
			activityPrefix + "activity StartToClose timeout (type: StartToClose)",
			"activity StartToClose timeout (type: StartToClose)",
		},
		{
			"สาเหตุที่ถูกห่อซ้ำหลายชั้น (แต่ละชั้นเป็นส่วนท้ายของชั้นก่อน) เหลือชั้นเดียว",
			activityPrefix + `bot: request failed: Get "http://x:1/": dial tcp x:1: connect: connection refused (type: wrapError, retryable: true): Get "http://x:1/": dial tcp x:1: connect: connection refused (type: wrapError, retryable: true): dial tcp x:1: connect: connection refused (type: wrapError, retryable: true): connect: connection refused (type: wrapError, retryable: true): connection refused (type: errorString, retryable: true)`,
			`bot: request failed: Get "http://x:1/": dial tcp x:1: connect: connection refused`,
		},
		{"ข้อความที่ซ้ำกันเองแต่ไม่ใช่โซ่ของสาเหตุไม่ถูกแตะ", "disk full: retry later: disk full soon", "disk full: retry later: disk full soon"},
		{"ข้อความทั่วไปไม่แตะ", "boom", "boom"},
		{"ว่างเป็นว่าง", "", ""},
		{
			"ถ้าตัดแล้วไม่เหลืออะไร คืนข้อความเดิม",
			activityPrefix,
			activityPrefix,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := humanizeError(tt.in); got != tt.want {
				t.Errorf("humanizeError(%q)\n got  %q\n want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestHumanizeStepErrors_RewritesErrorsOnly(t *testing.T) {
	steps := humanizeStepErrors([]wfdomain.StepResult{
		{StepIndex: 0, Summary: "ok (type: keep, retryable: true)"},
		{StepIndex: 1, Error: "activity error (type: RunStep, scheduledEventID: 1, startedEventID: 2, identity: x): bad (type: e, retryable: true)"},
	})
	if steps[0].Summary != "ok (type: keep, retryable: true)" {
		t.Errorf("summary must not be touched, got %q", steps[0].Summary)
	}
	if steps[1].Error != "bad" {
		t.Errorf("error = %q, want bad", steps[1].Error)
	}
	if humanizeStepErrors(nil) != nil {
		t.Error("nil in, nil out")
	}
}
