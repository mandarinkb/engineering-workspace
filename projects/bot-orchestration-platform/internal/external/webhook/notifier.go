// Package webhook ส่งการแจ้งเตือน Workflow Run ที่ล้มเหลวด้วย HTTP POST JSON ไปที่ URL ที่ตั้งไว้
// (Discord, Slack, n8n หรือสคริปต์ใดก็ได้) ดู docs/specs/run-failure-webhook.md
package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"bop/internal/domain/runalert"
)

const requestTimeout = 10 * time.Second

// Notifier ส่ง Event ไปที่ URL เดียว
type Notifier struct {
	url    string
	client *http.Client
}

// New สร้าง Notifier — ไม่ตาม redirect (กันถูกพาไปที่อื่นพร้อม payload) และมี timeout
func New(webhookURL string) *Notifier {
	return &Notifier{
		url: webhookURL,
		client: &http.Client{
			Timeout:       requestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type failedStep struct {
	Index   int    `json:"index"`
	BotName string `json:"bot_name"`
	Error   string `json:"error"`
}

// payload เป็นรูปแบบ JSON ที่ส่งออก: text (Slack) และ content (Discord) เป็นข้อความเดียวกัน ที่เหลือ
// เป็นข้อมูลโครงสร้างสำหรับสคริปต์ของผู้ใช้ — field ที่ใช้เฉพาะแบบสรุปหรือเฉพาะรายตัวเป็น omitempty
type payload struct {
	Event        string       `json:"event"`
	Text         string       `json:"text"`
	Content      string       `json:"content"`
	WorkflowID   string       `json:"workflow_id,omitempty"`
	RunID        string       `json:"run_id,omitempty"`
	WorkflowName string       `json:"workflow_name,omitempty"`
	ScheduleID   string       `json:"schedule_id,omitempty"`
	Status       string       `json:"status,omitempty"`
	StartedAt    *time.Time   `json:"started_at,omitempty"`
	EndedAt      *time.Time   `json:"ended_at,omitempty"`
	URL          string       `json:"url,omitempty"`
	FailedSteps  []failedStep `json:"failed_steps,omitempty"`
	Suppressed   int          `json:"suppressed"`
	Count        int          `json:"count,omitempty"`
	Since        *time.Time   `json:"since,omitempty"`
}

func toPayload(e runalert.Event) payload {
	msg := e.Message()
	if e.Summary {
		return payload{Event: "workflow_runs.failed_summary", Text: msg, Content: msg, Count: e.Count, Since: &e.Since}
	}
	p := payload{
		Event: "workflow_run.failed", Text: msg, Content: msg,
		WorkflowID: e.WorkflowID, RunID: e.RunID, WorkflowName: e.WorkflowName, ScheduleID: e.ScheduleID,
		Status: e.Status, StartedAt: &e.StartedAt, EndedAt: &e.EndedAt, URL: e.URL, Suppressed: e.Suppressed,
	}
	for _, s := range e.FailedSteps {
		p.FailedSteps = append(p.FailedSteps, failedStep(s))
	}
	return p
}

// Notify ส่งหนึ่งครั้ง สถานะนอกช่วง 2xx (รวม redirect) เป็น error ข้อความ error ไม่มี URL เพราะ URL
// ของ webhook มักมี token อยู่ในเส้นทาง
func (n *Notifier) Notify(ctx context.Context, e runalert.Event) error {
	body, err := json.Marshal(toPayload(e))
	if err != nil {
		return fmt.Errorf("encode webhook payload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.url, bytes.NewReader(body))
	if err != nil {
		return errors.New("webhook: invalid URL")
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		// url.Error มี URL เต็มอยู่ข้างใน ตัดออกเหลือแต่สาเหตุ
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("webhook request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("webhook responded with status %d", resp.StatusCode)
	}
	return nil
}
