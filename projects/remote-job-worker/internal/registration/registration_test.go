package registration_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"remote-job-worker/internal/registration"
)

func payload() registration.Payload {
	timeout := 60
	return registration.Payload{
		Description: "example",
		TaskQueue:   "report-queue",
		ConfigSchema: []registration.ConfigField{
			{Key: "jobcode", Label: "Job Code", Type: "text", Required: true},
		},
		DefaultTimeoutSeconds: &timeout,
	}
}

func TestRegister_PutsTheDefinitionWithTheBearerToken(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotType string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotAuth, gotType = r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	if err := registration.Register(context.Background(), srv.URL, "tok-0123456789abcdef", "send-report", payload()); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPut || gotPath != "/job-definitions/send-report" || gotAuth != "Bearer tok-0123456789abcdef" || !strings.HasPrefix(gotType, "application/json") {
		t.Errorf("request = %s %s auth=%q type=%q", gotMethod, gotPath, gotAuth, gotType)
	}
	if gotBody["task_queue"] != "report-queue" || gotBody["description"] != "example" || gotBody["default_timeout_seconds"] != float64(60) {
		t.Errorf("body = %v", gotBody)
	}
	if schema, _ := gotBody["config_schema"].([]any); len(schema) != 1 {
		t.Errorf("config_schema = %v", gotBody["config_schema"])
	}
}

func TestRegister_EscapesTheJobNameInThePath(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { gotPath = r.URL.EscapedPath() }))
	defer srv.Close()
	_ = registration.Register(context.Background(), srv.URL, "t", "a/b c", payload())
	if gotPath != "/job-definitions/a%2Fb%20c" {
		t.Errorf("path = %q, want the name percent-encoded as a single segment", gotPath)
	}
}

func TestRegister_ClientErrorsArePermanentAndErrorsDoNotLeakTheTokenOrURL(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusConflict} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "task_queue is reserved", status)
		}))
		err := registration.Register(context.Background(), srv.URL+"/secret-path", "tok-0123456789abcdef", "x", payload())
		srv.Close()
		var perm *registration.PermanentError
		if !errors.As(err, &perm) {
			t.Fatalf("status %d: err = %v, want a PermanentError (retrying cannot help)", status, err)
		}
		if strings.Contains(err.Error(), "tok-0123456789abcdef") || strings.Contains(err.Error(), "secret-path") {
			t.Errorf("status %d: the error leaks the token or URL: %v", status, err)
		}
		if !strings.Contains(err.Error(), "task_queue is reserved") {
			t.Errorf("status %d: the error should carry BOP's message, got %v", status, err)
		}
	}
}

func TestRegister_ServerErrorsAreRetryable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer srv.Close()
	err := registration.Register(context.Background(), srv.URL, "t", "x", payload())
	var perm *registration.PermanentError
	if err == nil || errors.As(err, &perm) {
		t.Fatalf("err = %v, want a non-permanent error for a 502", err)
	}
}

func TestRegisterWithRetry_KeepsTryingUntilBOPIsUp(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	err := registration.RegisterWithRetry(context.Background(), srv.URL, "t", "x", payload(), registration.WithBackoff(time.Millisecond, 5*time.Millisecond))
	if err != nil || calls.Load() != 3 {
		t.Fatalf("err=%v after %d calls, want success on the third", err, calls.Load())
	}
}

func TestRegisterWithRetry_StopsImmediatelyOnAPermanentError(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	err := registration.RegisterWithRetry(context.Background(), srv.URL, "wrong", "x", payload(), registration.WithBackoff(time.Millisecond, time.Millisecond))
	var perm *registration.PermanentError
	if !errors.As(err, &perm) || calls.Load() != 1 {
		t.Fatalf("err=%v calls=%d, want one attempt and a PermanentError", err, calls.Load())
	}
}

func TestRegisterWithRetry_StopsWhenTheContextIsCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err := registration.RegisterWithRetry(ctx, srv.URL, "t", "x", payload(), registration.WithBackoff(10*time.Millisecond, 10*time.Millisecond))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the context error", err)
	}
}

func TestRegister_DoesNotFollowRedirects(t *testing.T) {
	hit := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	if err := registration.Register(context.Background(), srv.URL, "tok", "x", payload()); err == nil {
		t.Fatal("a redirect must be treated as a failure")
	}
	if hit {
		t.Error("the redirect was followed and the token would have been sent to another host")
	}
}
