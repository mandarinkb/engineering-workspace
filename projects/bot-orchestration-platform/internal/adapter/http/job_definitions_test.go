package http_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apihttp "bop/internal/adapter/http"
	"bop/internal/repository/memory"
	"bop/internal/usecase/jobregistry"
)

func newRegistryServer(t *testing.T, anonymous bool) *httptest.Server {
	t.Helper()
	svc := jobregistry.NewService(memory.NewJobDefinitionRepository(), func() []string { return []string{"stub-bot"} })
	srv, auth := newAPIServerWith(t, apihttp.WithJobRegistry(svc))
	var h http.Handler = srv
	if !anonymous {
		h = withSession(t, auth, srv)
	}
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts
}

func do(t *testing.T, method, url, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

const validBody = `{"description":"ส่งรายงาน","task_queue":"report-queue","config_schema":[{"key":"report_id","label":"Report ID","type":"text","required":true}],"default_timeout_seconds":300}`

func TestJobDefinitions_CreateUpdateGetListDelete(t *testing.T) {
	ts := newRegistryServer(t, false)
	url := ts.URL + "/job-definitions"

	status, body := do(t, http.MethodPut, url+"/send-report", validBody)
	if status != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", status, body)
	}
	var created map[string]any
	if err := json.Unmarshal([]byte(body), &created); err != nil {
		t.Fatal(err)
	}
	if created["name"] != "send-report" || created["task_queue"] != "report-queue" || created["default_timeout_seconds"] != float64(300) {
		t.Errorf("created = %v", created)
	}

	status, body = do(t, http.MethodPut, url+"/send-report", `{"task_queue":"report-queue-2"}`)
	if status != http.StatusOK {
		t.Fatalf("update = %d %s, want 200", status, body)
	}
	if !strings.Contains(body, `"config_schema":[]`) {
		t.Errorf("a replaced definition without a schema must report [] not null: %s", body)
	}

	status, body = do(t, http.MethodGet, url+"/send-report", "")
	if status != http.StatusOK || !strings.Contains(body, "report-queue-2") {
		t.Fatalf("get = %d %s", status, body)
	}

	if status, _ = do(t, http.MethodPut, url+"/another", validBody); status != http.StatusCreated {
		t.Fatalf("second create = %d", status)
	}
	status, body = do(t, http.MethodGet, url, "")
	var list []map[string]any
	if err := json.Unmarshal([]byte(body), &list); err != nil || status != http.StatusOK || len(list) != 2 || list[0]["name"] != "another" {
		t.Fatalf("list = %d %s (err %v), want 2 items sorted by name", status, body, err)
	}

	if status, _ = do(t, http.MethodDelete, url+"/send-report", ""); status != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", status)
	}
	if status, _ = do(t, http.MethodGet, url+"/send-report", ""); status != http.StatusNotFound {
		t.Errorf("get after delete = %d, want 404", status)
	}
	if status, _ = do(t, http.MethodDelete, url+"/send-report", ""); status != http.StatusNotFound {
		t.Errorf("delete again = %d, want 404", status)
	}
}

func TestJobDefinitions_RejectsBadRequests(t *testing.T) {
	ts := newRegistryServer(t, false)
	url := ts.URL + "/job-definitions"
	tests := []struct {
		name, path, body string
		want             int
		mention          string
	}{
		{"JSON เสีย", "/ok-name", `not json`, http.StatusBadRequest, ""},
		{"ชนิดของ timeout ผิด", "/ok-name", `{"task_queue":"q","default_timeout_seconds":"abc"}`, http.StatusBadRequest, ""},
		{"ชื่อผิดรูปแบบ", "/Bad_Name", validBody, http.StatusBadRequest, "name"},
		{"คิวว่าง", "/ok-name", `{"task_queue":""}`, http.StatusBadRequest, "task_queue"},
		{"คิวที่สงวนไว้", "/ok-name", `{"task_queue":"bop-workflows"}`, http.StatusBadRequest, "task_queue"},
		{"key ซ้ำ", "/ok-name", `{"task_queue":"q","config_schema":[{"key":"a","label":"A","type":"text"},{"key":"a","label":"B","type":"text"}]}`, http.StatusBadRequest, "config_schema[1].key"},
		{"timeout เป็น 0", "/ok-name", `{"task_queue":"q","default_timeout_seconds":0}`, http.StatusBadRequest, "default_timeout_seconds"},
		{"ชื่อชนกับ Bot ที่ฝังอยู่", "/stub-bot", validBody, http.StatusConflict, "built-in"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := do(t, http.MethodPut, url+tt.path, tt.body)
			if status != tt.want {
				t.Fatalf("status = %d (%s), want %d", status, body, tt.want)
			}
			if tt.mention != "" && !strings.Contains(body, tt.mention) {
				t.Errorf("body %q should mention %q", body, tt.mention)
			}
		})
	}
	if status, body := do(t, http.MethodGet, url, ""); status != http.StatusOK || strings.TrimSpace(body) != "[]" {
		t.Errorf("rejected requests must not store anything, got %d %s", status, body)
	}
}

func TestJobDefinitions_RequireASession(t *testing.T) {
	ts := newRegistryServer(t, true)
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/job-definitions"},
		{http.MethodGet, "/job-definitions/x"},
		{http.MethodPut, "/job-definitions/x"},
		{http.MethodDelete, "/job-definitions/x"},
	} {
		if status, _ := do(t, c.method, ts.URL+c.path, validBody); status != http.StatusUnauthorized {
			t.Errorf("%s %s without a session = %d, want 401", c.method, c.path, status)
		}
	}
}

func TestJobDefinitions_NotServedWithoutTheRegistryOption(t *testing.T) {
	ts := newTestServer(t) // ไม่ได้ส่ง WithJobRegistry
	if status, _ := do(t, http.MethodGet, ts.URL+"/job-definitions", ""); status != http.StatusNotFound {
		t.Errorf("status = %d, want 404 when the registry is not configured", status)
	}
}
