package jobregistry

import (
	"context"
	"fmt"
	"sync"
	"time"

	"bop/internal/domain/apperr"
	"bop/internal/domain/jobdef"
)

const (
	// workersTTL คืออายุแคชของจำนวน worker ต่อคิว กัน dashboard ที่ poll รายการทุกไม่กี่วินาทีไปถาม Temporal ถี่เกินไป
	workersTTL = 10 * time.Second
	// probeTimeout จำกัดเวลาถามคิวหนึ่ง ไม่ให้ Temporal ที่ตอบช้าลากหน้ารายการทั้งหน้า
	probeTimeout = 3 * time.Second
)

// WithWorkerProbe เปิดการเช็คว่ามี worker ดึงคิวของ Job อยู่ไหม (ไม่ส่ง = ไม่ทราบสถานะเสมอ)
func WithWorkerProbe(p jobdef.WorkerProbe) Option { return func(s *Service) { s.probe = p } }

type cachedCount struct {
	n  int
	at time.Time
}

// workersCache แยกเป็น struct ของตัวเอง เพื่อให้ Service ยังคัดลอก/สร้างได้ง่ายและล็อกเฉพาะส่วนนี้
type workersCache struct {
	mu      sync.Mutex
	entries map[string]cachedCount
}

// DefinitionStatus คือ Job Definition พร้อมสถานะ worker — WorkersOnline เป็น nil เมื่อไม่ทราบ (ไม่มีตัวถาม
// หรือถาม Temporal ไม่ได้)
type DefinitionStatus struct {
	jobdef.Definition
	WorkersOnline *int
}

// WorkersOnline คืนจำนวน worker ที่ดึงคิวนี้อยู่ nil = ไม่ทราบ (ไม่ถือเป็น error เพราะสถานะนี้เป็นข้อมูลเสริม)
// ผลถูกแคช 10 วินาที ข้อผิดพลาดไม่ถูกแคช
func (s *Service) WorkersOnline(ctx context.Context, queue string) *int {
	if s.probe == nil {
		return nil
	}
	s.cache.mu.Lock()
	if e, ok := s.cache.entries[queue]; ok && s.now().Sub(e.at) < workersTTL {
		s.cache.mu.Unlock()
		n := e.n
		return &n
	}
	s.cache.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	n, err := s.probe.PollerCount(ctx, queue)
	if err != nil {
		return nil
	}
	s.cache.mu.Lock()
	if s.cache.entries == nil {
		s.cache.entries = map[string]cachedCount{}
	}
	s.cache.entries[queue] = cachedCount{n: n, at: s.now()}
	s.cache.mu.Unlock()
	return &n
}

// ListWithStatus คืนทุก Job พร้อมสถานะ worker ถามแต่ละคิวครั้งเดียวคู่ขนานกัน (Job หลายตัวใช้คิวเดียวกันได้)
func (s *Service) ListWithStatus(ctx context.Context) ([]DefinitionStatus, error) {
	defs, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	byQueue := map[string]*int{}
	var queues []string
	for _, d := range defs {
		if _, seen := byQueue[d.TaskQueue]; !seen {
			byQueue[d.TaskQueue] = nil
			queues = append(queues, d.TaskQueue)
		}
	}
	results := make([]*int, len(queues))
	var wg sync.WaitGroup
	for i, q := range queues {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = s.WorkersOnline(ctx, q)
		}()
	}
	wg.Wait()
	for i, q := range queues {
		byQueue[q] = results[i]
	}
	out := make([]DefinitionStatus, 0, len(defs))
	for _, d := range defs {
		out = append(out, DefinitionStatus{Definition: d, WorkersOnline: byQueue[d.TaskQueue]})
	}
	return out, nil
}

// GetWithStatus คืน Job หนึ่งตัวพร้อมสถานะ worker
func (s *Service) GetWithStatus(ctx context.Context, name string) (*DefinitionStatus, error) {
	d, err := s.repo.Get(ctx, name)
	if err != nil {
		return nil, err
	}
	return &DefinitionStatus{Definition: *d, WorkersOnline: s.WorkersOnline(ctx, d.TaskQueue)}, nil
}

// CheckWorkers คืน apperr.ErrConflict เมื่อ "ทราบแน่ว่าไม่มี worker" ดึงคิวของ Job (การรันครั้งเดียวตอนนี้จะค้าง
// รอเงียบๆ) ไม่ทราบสถานะ (ถามไม่ได้) ไม่ถือว่าบล็อก — Schedule ไม่เรียกฟังก์ชันนี้ ตามสเปก
func (s *Service) CheckWorkers(ctx context.Context, d jobdef.Definition) error {
	if n := s.WorkersOnline(ctx, d.TaskQueue); n != nil && *n == 0 {
		return apperr.Conflict(fmt.Sprintf("no worker is polling queue %q for job %q; start its container first, or pass force=true to run anyway", d.TaskQueue, d.Name))
	}
	return nil
}
