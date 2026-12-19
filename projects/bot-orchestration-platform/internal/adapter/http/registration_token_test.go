package http_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	apihttp "bop/internal/adapter/http"
	"bop/internal/repository/memory"
	"bop/internal/usecase/jobregistry"
)

// newTokenServer คือ server ที่ "ไม่มี session แนบให้" (ลูกค้าต้องพิสูจน์ตัวเองด้วย token หรือ cookie เอง) และตั้ง
// token ลงทะเบียนตามที่ระบุ (ว่าง = ปิดช่องทางนี้)
func newTokenServer(t *testing.T, token string) *httptest.Server {
	t.Helper()
	reg := jobregistry.NewService(memory.NewJobDefinitionRepository(), func() []string { return []string{"stub-bot"} })
	opts := []apihttp.ServerOption{apihttp.WithJobRegistry(reg)}
	if token != "" {
		opts = append(opts, apihttp.WithRegistrationToken(token))
	}
	srv, _ := newAPIServerWith(t, opts...)
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return ts
}

func doWithAuth(t *testing.T, method, url, body, authorization string) int {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestRegistrationToken_LetsAContainerRegisterItselfWithoutASession(t *testing.T) {
	ts := newTokenServer(t, "s3cret-token")
	url := ts.URL + "/job-definitions/send-report"

	if status := doWithAuth(t, http.MethodPut, url, validBody, "Bearer s3cret-token"); status != http.StatusCreated {
		t.Fatalf("register with the right token = %d, want 201", status)
	}
	if status := doWithAuth(t, http.MethodPut, url, validBody, "Bearer s3cret-token"); status != http.StatusOK {
		t.Fatalf("register again (update) = %d, want 200", status)
	}
}

func TestRegistrationToken_RejectsWrongOrMalformedTokens(t *testing.T) {
	ts := newTokenServer(t, "s3cret-token")
	url := ts.URL + "/job-definitions/send-report"
	for _, h := range []string{"Bearer wrong", "Bearer ", "Bearer s3cret-token-extra", "Bearer S3CRET-TOKEN", "Basic czNjcmV0LXRva2Vu"} {
		if status := doWithAuth(t, http.MethodPut, url, validBody, h); status != http.StatusUnauthorized {
			t.Errorf("Authorization %q = %d, want 401", h, status)
		}
	}
	if status := doWithAuth(t, http.MethodPut, url, validBody, ""); status != http.StatusUnauthorized {
		t.Errorf("no credentials = %d, want 401", status)
	}
	// ไม่มีอะไรถูกบันทึกจากคำขอที่ถูกปฏิเสธ
	if status := doWithAuth(t, http.MethodGet, url, "", "Bearer s3cret-token"); status != http.StatusUnauthorized {
		t.Errorf("the token must not even read: GET = %d, want 401", status)
	}
}

func TestRegistrationToken_WorksOnlyForPutOfASingleDefinition(t *testing.T) {
	ts := newTokenServer(t, "s3cret-token")
	bearer := "Bearer s3cret-token"
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/job-definitions"},
		{http.MethodGet, "/job-definitions/x"},
		{http.MethodDelete, "/job-definitions/x"},
		{http.MethodPost, "/job-definitions/x/runs"},
		{http.MethodPut, "/schedules/x"},
		{http.MethodPost, "/workflow-runs"},
		{http.MethodGet, "/bots"},
		{http.MethodGet, "/jobs"},
	} {
		if status := doWithAuth(t, c.method, ts.URL+c.path, validBody, bearer); status != http.StatusUnauthorized {
			t.Errorf("%s %s with the registration token = %d, want 401", c.method, c.path, status)
		}
	}
}

func TestRegistrationToken_DisabledWhenNotConfigured(t *testing.T) {
	ts := newTokenServer(t, "")
	for _, h := range []string{"Bearer anything", "Bearer "} {
		if status := doWithAuth(t, http.MethodPut, ts.URL+"/job-definitions/send-report", validBody, h); status != http.StatusUnauthorized {
			t.Errorf("Authorization %q with no token configured = %d, want 401", h, status)
		}
	}
}

func TestRegistrationToken_ASessionStillWorksAsBefore(t *testing.T) {
	svc := jobregistry.NewService(memory.NewJobDefinitionRepository(), func() []string { return nil })
	srv, auth := newAPIServerWith(t, apihttp.WithJobRegistry(svc), apihttp.WithRegistrationToken("s3cret-token"))
	ts := httptest.NewServer(withSession(t, auth, srv))
	t.Cleanup(ts.Close)
	if status := doWithAuth(t, http.MethodPut, ts.URL+"/job-definitions/send-report", validBody, ""); status != http.StatusCreated {
		t.Errorf("a logged-in user registering without a token = %d, want 201", status)
	}
}
