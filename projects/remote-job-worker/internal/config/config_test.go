package config_test

import (
	"strings"
	"testing"

	"remote-job-worker/internal/config"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoad_DefaultsForLocalDevelopmentAndRegistrationOff(t *testing.T) {
	cfg, err := config.Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TemporalAddress != "localhost:7233" || cfg.Namespace != "default" || cfg.TaskQueue != "external-job-queue" {
		t.Errorf("defaults = %+v", cfg)
	}
	if cfg.RegistrationEnabled() {
		t.Error("registration must be off unless BOP_URL is set")
	}
}

func TestLoad_ReadsEverythingFromTheEnvironment(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{
		"TEMPORAL_ADDRESS": "temporal.internal:7233", "TEMPORAL_NAMESPACE": "prod", "TASK_QUEUE": "report-queue",
		"BOP_URL": "http://bop.internal:8080/", "BOP_REGISTRATION_TOKEN": "0123456789abcdef", "JOB_NAME": "send-report",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TemporalAddress != "temporal.internal:7233" || cfg.Namespace != "prod" || cfg.TaskQueue != "report-queue" ||
		cfg.BopURL != "http://bop.internal:8080" || cfg.JobName != "send-report" || !cfg.RegistrationEnabled() {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestLoad_RegistrationNeedsAJobNameAndTokenAndAValidURL(t *testing.T) {
	base := map[string]string{"BOP_URL": "http://bop:8080", "BOP_REGISTRATION_TOKEN": "0123456789abcdef", "JOB_NAME": "send-report"}
	for name, mutate := range map[string]func(map[string]string){
		"ไม่มีชื่อ Job":   func(m map[string]string) { delete(m, "JOB_NAME") },
		"ไม่มี token":     func(m map[string]string) { delete(m, "BOP_REGISTRATION_TOKEN") },
		"URL ไม่ใช่ http": func(m map[string]string) { m["BOP_URL"] = "ftp://bop" },
		"URL ผิดรูปแบบ":   func(m map[string]string) { m["BOP_URL"] = "not a url" },
	} {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		mutate(m)
		_, err := config.Load(env(m))
		if err == nil {
			t.Errorf("%s: want an error", name)
			continue
		}
		if strings.Contains(err.Error(), "0123456789abcdef") {
			t.Errorf("%s: the error must not echo the token: %v", name, err)
		}
	}
}
