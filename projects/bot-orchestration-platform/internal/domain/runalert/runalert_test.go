package runalert_test

import (
	"strings"
	"testing"
	"time"

	"bop/internal/domain/runalert"
)

func TestMessage_HeadlineNamesTheWorkflowIDNotTheWorkflowType(t *testing.T) {
	// workflow_name ที่ API ให้มาเป็นชนิด "Execute" เหมือนกันทุก Run จึงบอกอะไรไม่ได้ ใช้ workflow ID แทน
	msg := runalert.Event{WorkflowID: "backup-abc", WorkflowName: "Execute", Status: "Failed", URL: "http://d/workflow-runs/backup-abc"}.Message()
	if !strings.Contains(strings.SplitN(msg, "\n", 2)[0], "backup-abc") {
		t.Errorf("headline should name the workflow ID, got %q", msg)
	}
	if strings.Contains(msg, "Execute") {
		t.Errorf("message should not show the workflow type, got %q", msg)
	}
}

func TestMessage_Summary(t *testing.T) {
	msg := runalert.Event{Summary: true, Count: 42, Since: time.Date(2026, 12, 19, 1, 2, 3, 0, time.UTC)}.Message()
	if !strings.Contains(msg, "42") {
		t.Errorf("summary should state the count, got %q", msg)
	}
}
