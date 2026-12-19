// Package registration ลงทะเบียน Job ของ container นี้ใน BOP (PUT /job-definitions/{name} ด้วย Bearer token) ตอนเริ่ม
// ทำให้ deploy Job ใหม่แล้วปรากฏใน dashboard เองโดยไม่ต้องกรอกมือและไม่ต้อง deploy BOP — ดู
// projects/bot-orchestration-platform/docs/specs/job-registry.md
package registration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const requestTimeout = 10 * time.Second

// ConfigField คือช่อง config หนึ่งช่องที่ dashboard ใช้สร้างฟอร์มสั่งรัน Job นี้ (Type: "text" หรือ "url")
type ConfigField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

// Payload คือ body ของ PUT /job-definitions/{name} (ชื่ออยู่ใน path)
type Payload struct {
	Description           string        `json:"description"`
	TaskQueue             string        `json:"task_queue"`
	ConfigSchema          []ConfigField `json:"config_schema"`
	DefaultTimeoutSeconds *int          `json:"default_timeout_seconds,omitempty"`
	DefaultMaxAttempts    *int          `json:"default_max_attempts,omitempty"`
}

// PermanentError คือ error ที่ลองใหม่ก็ไม่หาย (BOP ปฏิเสธข้อมูลหรือ token: 4xx) ต้องแก้ค่าตั้งแล้ว deploy ใหม่
type PermanentError struct{ msg string }

func (e *PermanentError) Error() string { return e.msg }

var client = &http.Client{
	Timeout:       requestTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Register ลงทะเบียนหนึ่งครั้ง 2xx สำเร็จ, 4xx คืน *PermanentError, อย่างอื่น (5xx, เชื่อมต่อไม่ได้) คืน error ที่ลองใหม่ได้
// ข้อความ error ไม่มี token และไม่มี URL (ซึ่งอาจมีข้อมูลภายใน) มีแค่สถานะกับข้อความที่ BOP ตอบ
func Register(ctx context.Context, bopURL, token, name string, p Payload) error {
	body, err := json.Marshal(p)
	if err != nil {
		return &PermanentError{msg: "encode job definition: " + err.Error()}
	}
	endpoint := strings.TrimRight(bopURL, "/") + "/job-definitions/" + url.PathEscape(name)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint, bytes.NewReader(body))
	if err != nil {
		return &PermanentError{msg: "invalid BOP_URL"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("register job: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	text := fmt.Sprintf("register job: BOP answered %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return &PermanentError{msg: text}
	}
	return errors.New(text)
}

type retryOptions struct{ initial, max time.Duration }

// RetryOption ปรับ RegisterWithRetry
type RetryOption func(*retryOptions)

// WithBackoff ตั้งช่วงรอเริ่มต้นและสูงสุดระหว่างการลองใหม่ (ค่าเริ่มต้น 1 วินาที สูงสุด 30 วินาที, คูณสอง)
func WithBackoff(initial, max time.Duration) RetryOption {
	return func(o *retryOptions) { o.initial, o.max = initial, max }
}

// RegisterWithRetry ลงทะเบียนจนสำเร็จ: เชื่อมต่อไม่ได้หรือ 5xx (เช่น BOP ยังไม่ขึ้น) รอแล้วลองใหม่ด้วย backoff, 4xx
// หยุดทันทีด้วย *PermanentError, ctx ถูกยกเลิกหยุดด้วย error ของ ctx
func RegisterWithRetry(ctx context.Context, bopURL, token, name string, p Payload, opts ...RetryOption) error {
	o := retryOptions{initial: time.Second, max: 30 * time.Second}
	for _, opt := range opts {
		opt(&o)
	}
	wait := o.initial
	for {
		err := Register(ctx, bopURL, token, name, p)
		if err == nil {
			return nil
		}
		var perm *PermanentError
		if errors.As(err, &perm) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Printf("registration failed, retrying in %s: %v", wait, err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, o.max)
	}
}
