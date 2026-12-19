// Package jobdef คือทะเบียน Job (Job Definition): รายการที่อธิบายงานชนิดหนึ่งซึ่ง container ภายนอกทำได้ —
// ชื่อ, task queue ที่ container ดึงงาน, ช่อง config ที่ต้องกรอก และค่าเริ่มต้น ดู docs/specs/job-registry.md
//
// ไม่ใช่ "Job" เดี่ยวของ internal/domain/job (การสั่ง Bot ตัวเดียวรันครั้งเดียว)
package jobdef

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"bop/internal/domain/bot"
)

// ReservedTaskQueue คือคิวของ worker ใน BOP เอง (ต้องเท่ากับ temporal.TaskQueueName — มี test ใน
// internal/external/temporal ยืนยัน) Job ภายนอกห้ามใช้ เพราะจะไปปนกับ activity ของ Bot ที่ฝังอยู่
const ReservedTaskQueue = "bop-workflows"

const (
	maxDescriptionRunes = 500
	maxConfigFields     = 50
	maxLabelRunes       = 100
)

var (
	nameRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)
	queueRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	keyRe   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

// Definition คือ Job หนึ่งรายการในทะเบียน ชุดค่า default ที่เป็น nil แปลว่าไม่ได้ตั้ง (ใช้ค่ากลางของระบบ)
type Definition struct {
	Name                  string            `json:"name"`
	Description           string            `json:"description"`
	TaskQueue             string            `json:"task_queue"`
	ConfigSchema          []bot.ConfigField `json:"config_schema"`
	DefaultTimeoutSeconds *int              `json:"default_timeout_seconds,omitempty"`
	DefaultMaxAttempts    *int              `json:"default_max_attempts,omitempty"`
	CreatedAt             time.Time         `json:"created_at"`
	UpdatedAt             time.Time         `json:"updated_at"`
}

// Clone คืนสำเนาที่ไม่ใช้ slice/pointer ร่วมกับต้นฉบับ (repository แบบ memory ใช้กันการแก้ข้ามกัน)
func (d Definition) Clone() Definition {
	d.ConfigSchema = slices.Clone(d.ConfigSchema)
	if d.DefaultTimeoutSeconds != nil {
		n := *d.DefaultTimeoutSeconds
		d.DefaultTimeoutSeconds = &n
	}
	if d.DefaultMaxAttempts != nil {
		n := *d.DefaultMaxAttempts
		d.DefaultMaxAttempts = &n
	}
	return d
}

// Repository คือ port การเก็บทะเบียน — Get/Delete ที่ไม่พบคืน error ที่ errors.Is(err, apperr.ErrNotFound)
type Repository interface {
	// List คืนทุกรายการ เรียงตามชื่อ (a-z)
	List(ctx context.Context) ([]Definition, error)
	Get(ctx context.Context, name string) (*Definition, error)
	// Upsert สร้างใหม่หรือแทนที่ทั้งก้อน: รายการเดิมคง CreatedAt ไว้และใช้ UpdatedAt ที่ส่งมา คืน created=true
	// เมื่อเป็นรายการใหม่
	Upsert(ctx context.Context, d Definition) (created bool, err error)
	Delete(ctx context.Context, name string) error
}

// Validate ตรวจรูปแบบของ Definition (ไม่ตรวจว่าชื่อชนกับ Bot ที่ฝังอยู่ — นั่นเป็นหน้าที่ของ usecase ที่รู้รายชื่อ)
// ข้อความ error ระบุชื่อ field ที่ผิดเสมอ
func Validate(d Definition) error {
	if !nameRe.MatchString(d.Name) {
		return fmt.Errorf("name must match %s (lowercase letters, digits and dashes, 2-63 characters)", nameRe)
	}
	if utf8.RuneCountInString(d.Description) > maxDescriptionRunes {
		return fmt.Errorf("description must be at most %d characters", maxDescriptionRunes)
	}
	if !queueRe.MatchString(d.TaskQueue) {
		return fmt.Errorf("task_queue must match %s", queueRe)
	}
	if d.TaskQueue == ReservedTaskQueue {
		return fmt.Errorf("task_queue %q is reserved for BOP's own worker", ReservedTaskQueue)
	}
	if len(d.ConfigSchema) > maxConfigFields {
		return fmt.Errorf("config_schema must have at most %d fields", maxConfigFields)
	}
	seen := make(map[string]bool, len(d.ConfigSchema))
	for i, f := range d.ConfigSchema {
		if !keyRe.MatchString(f.Key) {
			return fmt.Errorf("config_schema[%d].key must match %s", i, keyRe)
		}
		if seen[f.Key] {
			return fmt.Errorf("config_schema[%d].key %q is duplicated", i, f.Key)
		}
		seen[f.Key] = true
		if strings.TrimSpace(f.Label) == "" || utf8.RuneCountInString(f.Label) > maxLabelRunes {
			return fmt.Errorf("config_schema[%d].label must be 1-%d characters", i, maxLabelRunes)
		}
		if f.Type != bot.ConfigFieldText && f.Type != bot.ConfigFieldURL {
			return fmt.Errorf("config_schema[%d].type must be %q or %q", i, bot.ConfigFieldText, bot.ConfigFieldURL)
		}
	}
	if d.DefaultTimeoutSeconds != nil && *d.DefaultTimeoutSeconds < 1 {
		return fmt.Errorf("default_timeout_seconds must be at least 1")
	}
	if d.DefaultMaxAttempts != nil && *d.DefaultMaxAttempts < 1 {
		return fmt.Errorf("default_max_attempts must be at least 1")
	}
	return nil
}

// WorkerProbe ถามว่าคิวหนึ่งมี worker ดึงงานอยู่กี่ตัว (ตอนนี้ implement ด้วย Temporal DescribeTaskQueue) ค่านี้เป็น
// "ผู้ดึงคิวในไม่กี่นาทีที่ผ่านมา" ไม่ใช่การรับประกันว่าพร้อมรับงานเดี๋ยวนี้ — worker ที่เพิ่งดับอาจยังนับอยู่สั้นๆ
type WorkerProbe interface {
	PollerCount(ctx context.Context, taskQueue string) (int, error)
}
