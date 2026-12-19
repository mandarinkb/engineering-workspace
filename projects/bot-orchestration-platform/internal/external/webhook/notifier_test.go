package webhook_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bop/internal/domain/runalert"
	"bop/internal/external/webhook"
)

func sampleEvent() runalert.Event {
	return runalert.Event{
		WorkflowID: "wf-1", RunID: "run-1", WorkflowName: "check", ScheduleID: "sched", Status: "Failed",
		StartedAt: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC), EndedAt: time.Date(2026, 12, 19, 12, 0, 5, 0, time.UTC),
		URL:         "http://dash/workflow-runs/wf-1",
		FailedSteps: []runalert.FailedStep{{Index: 1, BotName: "http-status-checker", Error: "connection refused"}},
		Suppressed:  2,
	}
}

func TestNotify_PostsJSONPayloadWithBothTextFields(t *testing.T) {
	var gotBody []byte
	var gotType, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		gotType = r.Header.Get("Content-Type")
		gotMethod = r.Method
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	if err := webhook.New(srv.URL).Notify(context.Background(), sampleEvent()); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost || !strings.HasPrefix(gotType, "application/json") {
		t.Errorf("method=%s content-type=%s", gotMethod, gotType)
	}
	var p map[string]any
	if err := json.Unmarshal(gotBody, &p); err != nil {
		t.Fatalf("body is not JSON: %v (%s)", err, gotBody)
	}
	for _, k := range []string{"text", "content"} {
		if s, _ := p[k].(string); !strings.Contains(s, "check") || !strings.Contains(s, "connection refused") || !strings.Contains(s, "http://dash/workflow-runs/wf-1") {
			t.Errorf("%s = %q, want the readable summary with workflow, error and link", k, s)
		}
	}
	if p["event"] != "workflow_run.failed" || p["workflow_id"] != "wf-1" || p["run_id"] != "run-1" || p["schedule_id"] != "sched" || p["status"] != "Failed" || p["url"] != "http://dash/workflow-runs/wf-1" {
		t.Errorf("unexpected payload %v", p)
	}
	if p["suppressed"] != float64(2) {
		t.Errorf("suppressed = %v, want 2", p["suppressed"])
	}
	steps, _ := p["failed_steps"].([]any)
	if len(steps) != 1 {
		t.Fatalf("failed_steps = %v", p["failed_steps"])
	}
}

func TestNotify_SummaryEvent(t *testing.T) {
	var p map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &p)
	}))
	defer srv.Close()
	err := webhook.New(srv.URL).Notify(context.Background(), runalert.Event{Summary: true, Count: 42, Since: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if p["event"] != "workflow_runs.failed_summary" || p["count"] != float64(42) {
		t.Errorf("payload = %v", p)
	}
}

func TestNotify_NonSuccessStatusIsAnErrorThatDoesNotLeakTheURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer srv.Close()
	url := srv.URL + "/secret-token-123"
	err := webhook.New(url).Notify(context.Background(), sampleEvent())
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("want an error mentioning 502, got %v", err)
	}
	if strings.Contains(err.Error(), "secret-token-123") {
		t.Errorf("error leaks the webhook URL: %v", err)
	}
}

func TestNotify_DoesNotFollowRedirects(t *testing.T) {
	hit := false
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer srv.Close()

	if err := webhook.New(srv.URL).Notify(context.Background(), sampleEvent()); err == nil {
		t.Fatal("a redirect response must be treated as a failure")
	}
	if hit {
		t.Error("redirect was followed")
	}
}

func TestNotify_ConnectionErrorDoesNotLeakTheURL(t *testing.T) {
	err := webhook.New("http://127.0.0.1:1/secret-token-456").Notify(context.Background(), sampleEvent())
	if err == nil {
		t.Fatal("expected a connection error")
	}
	if strings.Contains(err.Error(), "secret-token-456") {
		t.Errorf("error leaks the webhook URL: %v", err)
	}
}
