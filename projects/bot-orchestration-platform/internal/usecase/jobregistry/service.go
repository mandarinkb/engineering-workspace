// Package jobregistry คือ usecase ของทะเบียน Job (docs/specs/job-registry.md): เพิ่ม/แก้/ลบ/ดู Job Definition
// พร้อมตรวจความถูกต้อง รู้จักแค่ port ใน internal/domain
package jobregistry

import (
	"context"
	"fmt"
	"slices"
	"time"

	"bop/internal/domain/apperr"
	"bop/internal/domain/bot"
	"bop/internal/domain/jobdef"
)

// Input คือข้อมูลที่ผู้เรียกกำหนดเองของ Job หนึ่งรายการ (ชื่ออยู่ใน path จึงไม่อยู่ที่นี่)
type Input struct {
	Description           string
	TaskQueue             string
	ConfigSchema          []bot.ConfigField
	DefaultTimeoutSeconds *int
	DefaultMaxAttempts    *int
}

// Option ปรับค่าของ Service
type Option func(*Service)

// WithClock ใช้นาฬิกาที่กำหนด (ทดสอบ)
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// Service จัดการทะเบียน Job
type Service struct {
	repo     jobdef.Repository
	builtins func() []string
	now      func() time.Time
	probe    jobdef.WorkerProbe // nil = ไม่ทราบสถานะ worker
	cache    workersCache
}

// NewService สร้าง Service — builtins คืนชื่อ Bot ที่ฝังอยู่ใน BOP (ชื่อ Job ในทะเบียนห้ามซ้ำกับชื่อเหล่านี้)
func NewService(repo jobdef.Repository, builtins func() []string, opts ...Option) *Service {
	s := &Service{repo: repo, builtins: builtins, now: time.Now}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// List คืนทุกรายการ เรียงตามชื่อ
func (s *Service) List(ctx context.Context) ([]jobdef.Definition, error) {
	return s.repo.List(ctx)
}

// Get คืนรายการตามชื่อ ไม่พบคืน apperr.ErrNotFound
func (s *Service) Get(ctx context.Context, name string) (*jobdef.Definition, error) {
	return s.repo.Get(ctx, name)
}

// Upsert สร้างหรือแทนที่ทั้งก้อน: ข้อมูลผิดคืน apperr.ErrInvalid ชื่อซ้ำกับ Bot ที่ฝังอยู่คืน apperr.ErrConflict
// สำเร็จคืนรายการที่เก็บแล้ว (CreatedAt ของรายการเดิมถูกคงไว้) และ created=true เมื่อเป็นรายการใหม่
func (s *Service) Upsert(ctx context.Context, name string, in Input) (jobdef.Definition, bool, error) {
	now := s.now()
	d := jobdef.Definition{
		Name: name, Description: in.Description, TaskQueue: in.TaskQueue, ConfigSchema: in.ConfigSchema,
		DefaultTimeoutSeconds: in.DefaultTimeoutSeconds, DefaultMaxAttempts: in.DefaultMaxAttempts,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := jobdef.Validate(d); err != nil {
		return jobdef.Definition{}, false, apperr.WrapInvalid(err)
	}
	if slices.Contains(s.builtins(), name) {
		return jobdef.Definition{}, false, apperr.Conflict(fmt.Sprintf("name %q is a built-in bot and cannot be registered as a Job", name))
	}
	created, err := s.repo.Upsert(ctx, d)
	if err != nil {
		return jobdef.Definition{}, false, err
	}
	stored, err := s.repo.Get(ctx, name)
	if err != nil {
		return jobdef.Definition{}, false, err
	}
	return *stored, created, nil
}

// Delete ลบรายการ ไม่พบคืน apperr.ErrNotFound — Schedule ที่สร้างไปแล้วไม่เปลี่ยน เพราะเก็บ task_queue
// ที่แปลงแล้วไว้ใน Step (ดู spec หัวข้อ "ถ่ายภาพ")
func (s *Service) Delete(ctx context.Context, name string) error {
	return s.repo.Delete(ctx, name)
}
