package memory

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"bop/internal/domain/apperr"
	"bop/internal/domain/bot"
	"bop/internal/domain/jobdef"
)

// JobDefinitionRepository เก็บทะเบียน Job ในหน่วยความจำ (โหมดไม่มีฐานข้อมูล: หายเมื่อ restart) ทุก method
// copy ค่าเข้า-ออกเสมอ ผู้เรียกจึงแก้ค่าที่ได้รับไปโดยไม่กระทบของที่เก็บ
type JobDefinitionRepository struct {
	mu   sync.RWMutex
	defs map[string]jobdef.Definition
}

var _ jobdef.Repository = (*JobDefinitionRepository)(nil)

// NewJobDefinitionRepository สร้างทะเบียนเปล่า
func NewJobDefinitionRepository() *JobDefinitionRepository {
	return &JobDefinitionRepository{defs: make(map[string]jobdef.Definition)}
}

// List คืนทุกรายการ เรียงตามชื่อ
func (r *JobDefinitionRepository) List(context.Context) ([]jobdef.Definition, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]jobdef.Definition, 0, len(r.defs))
	for _, d := range r.defs {
		out = append(out, d.Clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Get คืนรายการตามชื่อ ไม่พบคืน apperr.ErrNotFound
func (r *JobDefinitionRepository) Get(_ context.Context, name string) (*jobdef.Definition, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.defs[name]
	if !ok {
		return nil, apperr.WrapNotFound(fmt.Errorf("job definition %q not found", name))
	}
	c := d.Clone()
	return &c, nil
}

// Upsert สร้างหรือแทนที่ทั้งก้อน รายการเดิมคง CreatedAt ไว้
func (r *JobDefinitionRepository) Upsert(_ context.Context, d jobdef.Definition) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d = d.Clone()
	if d.ConfigSchema == nil {
		d.ConfigSchema = []bot.ConfigField{} // เหมือน PostgreSQL: schema ว่างคือ [] ไม่ใช่ null
	}
	existing, exists := r.defs[d.Name]
	if exists {
		d.CreatedAt = existing.CreatedAt
	}
	r.defs[d.Name] = d
	return !exists, nil
}

// Delete ลบตามชื่อ ไม่พบคืน apperr.ErrNotFound
func (r *JobDefinitionRepository) Delete(_ context.Context, name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.defs[name]; !ok {
		return apperr.WrapNotFound(fmt.Errorf("job definition %q not found", name))
	}
	delete(r.defs, name)
	return nil
}
