// Package runalert คือ port ของการแจ้งเตือน Workflow Run ที่ล้มเหลว: ข้อมูลของการแจ้งเตือนหนึ่งครั้ง (Event)
// และผู้ส่ง (Notifier) ให้ usecase (internal/usecase/failurenotify) กับตัวส่งจริง (internal/external/webhook)
// คุยกันผ่านที่นี่ ไม่ต้องรู้จักกัน
package runalert

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Notifier ส่งการแจ้งเตือนหนึ่งครั้ง คืน error ถ้าส่งไม่สำเร็จ (service จะลองใหม่รอบหน้า)
type Notifier interface {
	Notify(ctx context.Context, e Event) error
}

// FailedStep คือ Step ที่ล้มเหลวของ Run ที่แจ้ง
type FailedStep struct {
	Index   int    `json:"index"`
	BotName string `json:"bot_name"`
	Error   string `json:"error"`
}

// Event คือข้อมูลการแจ้งเตือนหนึ่งครั้ง — Summary = ข้อความสรุปของหลาย Run (Count/Since) ไม่ใช่ Run เดียว
type Event struct {
	Summary      bool
	Count        int
	Since        time.Time
	WorkflowID   string
	RunID        string
	WorkflowName string
	ScheduleID   string
	Status       string
	StartedAt    time.Time
	EndedAt      time.Time
	URL          string
	FailedSteps  []FailedStep
	// Suppressed คือจำนวน Run ของ Schedule เดียวกันที่ถูกกดไว้ด้วย cooldown ตั้งแต่การแจ้งครั้งก่อน
	Suppressed int
}

// Message คือข้อความสรุปอ่านง่ายสำหรับ Slack/Discord
func (e Event) Message() string {
	if e.Summary {
		return fmt.Sprintf("BOP: มี Workflow Run ล้มเหลว %d รายการตั้งแต่ %s (มากเกินกว่าจะแจ้งทีละรายการ)", e.Count, e.Since.Local().Format("2006-01-02 15:04:05"))
	}
	var b strings.Builder
	// ใช้ workflow ID เป็นหัวข้อ: workflow_name จาก API เป็นชนิด workflow ("Execute") เหมือนกันทุก Run บอกอะไรไม่ได้
	fmt.Fprintf(&b, "BOP: Workflow Run ล้มเหลว — %s (%s)", e.WorkflowID, e.Status)
	if e.ScheduleID != "" {
		fmt.Fprintf(&b, "\nSchedule: %s", e.ScheduleID)
	}
	for _, s := range e.FailedSteps {
		fmt.Fprintf(&b, "\nstep %d (%s): %s", s.Index, s.BotName, s.Error)
	}
	if e.Suppressed > 0 {
		fmt.Fprintf(&b, "\n(มีอีก %d รายการของ Schedule นี้ที่ไม่ได้แจ้งซ้ำ)", e.Suppressed)
	}
	if e.URL != "" {
		fmt.Fprintf(&b, "\n%s", e.URL)
	}
	return b.String()
}
