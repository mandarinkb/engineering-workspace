package jobdef_test

import (
	"fmt"
	"strings"
	"testing"

	"bop/internal/domain/bot"
	"bop/internal/domain/jobdef"
)

func valid() jobdef.Definition {
	return jobdef.Definition{
		Name:        "send-report",
		Description: "ส่งรายงานประจำวัน",
		TaskQueue:   "report-queue",
		ConfigSchema: []bot.ConfigField{
			{Key: "report_id", Label: "Report ID", Type: bot.ConfigFieldText, Required: true},
			{Key: "callback_url", Label: "Callback URL", Type: bot.ConfigFieldURL},
		},
	}
}

func intp(n int) *int { return &n }

func TestValidate_AcceptsAValidDefinition(t *testing.T) {
	if err := jobdef.Validate(valid()); err != nil {
		t.Fatalf("want valid, got %v", err)
	}
}

func TestValidate_AcceptsMinimalDefinitionAndDefaults(t *testing.T) {
	d := jobdef.Definition{Name: "ab", TaskQueue: "q", DefaultTimeoutSeconds: intp(1), DefaultMaxAttempts: intp(1)}
	if err := jobdef.Validate(d); err != nil {
		t.Fatalf("want valid, got %v", err)
	}
}

func TestValidate_RejectsBadInput(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*jobdef.Definition)
		wantErr string // ข้อความที่ต้องมีใน error (ชื่อ field ที่ผิด)
	}{
		{"ชื่อว่าง", func(d *jobdef.Definition) { d.Name = "" }, "name"},
		{"ชื่อมีตัวพิมพ์ใหญ่", func(d *jobdef.Definition) { d.Name = "SendReport" }, "name"},
		{"ชื่อขึ้นต้นด้วยขีด", func(d *jobdef.Definition) { d.Name = "-report" }, "name"},
		{"ชื่อมีช่องว่าง", func(d *jobdef.Definition) { d.Name = "send report" }, "name"},
		{"ชื่อสั้นเกินไป (1 ตัว)", func(d *jobdef.Definition) { d.Name = "a" }, "name"},
		{"ชื่อยาวเกิน 63", func(d *jobdef.Definition) { d.Name = strings.Repeat("a", 64) }, "name"},
		{"คำอธิบายยาวเกิน 500", func(d *jobdef.Definition) { d.Description = strings.Repeat("ก", 501) }, "description"},
		{"คิวว่าง", func(d *jobdef.Definition) { d.TaskQueue = "" }, "task_queue"},
		{"คิวมีช่องว่าง", func(d *jobdef.Definition) { d.TaskQueue = "my queue" }, "task_queue"},
		{"คิวขึ้นต้นด้วยจุด", func(d *jobdef.Definition) { d.TaskQueue = ".q" }, "task_queue"},
		{"คิวยาวเกิน 128", func(d *jobdef.Definition) { d.TaskQueue = strings.Repeat("q", 129) }, "task_queue"},
		{"คิวที่สงวนไว้ของ BOP เอง", func(d *jobdef.Definition) { d.TaskQueue = jobdef.ReservedTaskQueue }, "task_queue"},
		{"key ของช่องว่าง", func(d *jobdef.Definition) { d.ConfigSchema[0].Key = "" }, "config_schema[0].key"},
		{"key ขึ้นต้นด้วยตัวเลข", func(d *jobdef.Definition) { d.ConfigSchema[0].Key = "1id" }, "config_schema[0].key"},
		{"key มีตัวพิมพ์ใหญ่", func(d *jobdef.Definition) { d.ConfigSchema[1].Key = "CallbackURL" }, "config_schema[1].key"},
		{"key ซ้ำกัน", func(d *jobdef.Definition) { d.ConfigSchema[1].Key = "report_id" }, "config_schema[1].key"},
		{"label ว่าง", func(d *jobdef.Definition) { d.ConfigSchema[0].Label = "  " }, "config_schema[0].label"},
		{"ชนิดช่องที่ไม่รู้จัก", func(d *jobdef.Definition) { d.ConfigSchema[0].Type = "password" }, "config_schema[0].type"},
		{"ช่อง config เกิน 50", func(d *jobdef.Definition) {
			d.ConfigSchema = nil
			for i := 0; i < 51; i++ {
				d.ConfigSchema = append(d.ConfigSchema, bot.ConfigField{Key: fmt.Sprintf("k%d", i), Label: "l", Type: bot.ConfigFieldText})
			}
		}, "at most 50"},
		{"timeout เป็น 0", func(d *jobdef.Definition) { d.DefaultTimeoutSeconds = intp(0) }, "default_timeout_seconds"},
		{"attempts ติดลบ", func(d *jobdef.Definition) { d.DefaultMaxAttempts = intp(-1) }, "default_max_attempts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := valid()
			tt.mutate(&d)
			err := jobdef.Validate(d)
			if err == nil {
				t.Fatalf("want error mentioning %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q should mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestClone_DoesNotShareSliceOrPointers(t *testing.T) {
	d := valid()
	d.DefaultTimeoutSeconds = intp(30)
	cp := d.Clone()
	cp.ConfigSchema[0].Label = "changed"
	*cp.DefaultTimeoutSeconds = 99
	if d.ConfigSchema[0].Label == "changed" || *d.DefaultTimeoutSeconds != 30 {
		t.Errorf("clone shares state with the original: %+v", d)
	}
}
