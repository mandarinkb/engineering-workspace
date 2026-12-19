// Package failurenotify แจ้งเตือน Workflow Run ที่ล้มเหลวผ่านผู้ส่งภายนอก (webhook) ดู
// docs/specs/run-failure-webhook.md — ตรวจด้วยการ poll รายการ Run ที่ล้มเหลวแล้วเทียบกับ cursor
// (เวลาจบของ Run ล่าสุดที่จัดการแล้ว) ไม่แตะตัว workflow ของ Temporal
package failurenotify

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"bop/internal/domain/runalert"
	"bop/internal/domain/workflow"
)

const (
	// DefaultInterval คือความถี่ที่ poll
	DefaultInterval = 30 * time.Second
	// DefaultCooldown คือช่วงที่ไม่แจ้งซ้ำของ Schedule เดียวกัน
	DefaultCooldown = 10 * time.Minute

	// MaxIndividual คือจำนวน Run สูงสุดที่แจ้งแยกรายตัวในรอบเดียว เกินกว่านี้ส่งข้อความสรุปเดียว
	// (กัน webhook ถูกท่วมหลังระบบล่มนาน)
	MaxIndividual = 20

	// cursorPrecision: ที่เก็บ cursor (PostgreSQL timestamptz) ละเอียดแค่ไมโครวินาที แต่ Temporal ให้เวลาจบ
	// ระดับนาโนวินาที ต้องปัดเวลาจบเป็นหน่วยเดียวกันทั้งตอนเทียบและตอนบันทึก ไม่งั้น Run เดิมดูเหมือน
	// จบ "หลัง" cursor ที่ถูกปัดลงและถูกแจ้งซ้ำทุกรอบ
	cursorPrecision = time.Microsecond

	pageSize = 50
	maxPages = 10
	// lookback: Temporal เรียงรายการตามเวลาเริ่ม จึงไล่หน้าจนเจอ Run ที่เริ่มก่อน cursor เกินช่วงนี้
	// (สมมติว่าไม่มี Run ยาวเกินช่วงนี้) เพื่อไม่ให้พลาด Run ที่เริ่มนานแล้วแต่เพิ่งล้ม
	lookback = time.Hour
)

// RunSource คือส่วนของ workflowrun.Service ที่ใช้ — ประกาศเป็น interface ที่นี่เพื่อทดสอบด้วย fake
type RunSource interface {
	List(ctx context.Context, q workflow.RunQuery) (workflow.RunPage, error)
	Get(ctx context.Context, id string) (*workflow.RunDetail, error)
}

// CursorStore เก็บเวลาจบของ Run ล่าสุดที่จัดการแล้ว ให้อยู่รอดข้าม restart เมื่อมีฐานข้อมูล
type CursorStore interface {
	Load(ctx context.Context) (t time.Time, ok bool, err error)
	Save(ctx context.Context, t time.Time) error
}

// Option ปรับค่าของ Service
type Option func(*Service)

// WithClock ใช้นาฬิกาที่กำหนด (ทดสอบ)
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// WithBaseURL ตั้ง origin ของ dashboard ที่ใช้ทำลิงก์ไปหน้ารายละเอียด Run
func WithBaseURL(u string) Option { return func(s *Service) { s.baseURL = strings.TrimRight(u, "/") } }

// WithCooldown ตั้งช่วงที่ไม่แจ้งซ้ำของ Schedule เดียวกัน (0 = แจ้งทุกครั้ง)
func WithCooldown(d time.Duration) Option { return func(s *Service) { s.cooldown = d } }

// WithInterval ตั้งความถี่ที่ poll
func WithInterval(d time.Duration) Option { return func(s *Service) { s.interval = d } }

// Service ตรวจ Run ที่ล้มเหลวแล้วแจ้งผ่าน Notifier
type Service struct {
	runs     RunSource
	notifier runalert.Notifier
	cursor   CursorStore
	now      func() time.Time
	baseURL  string
	cooldown time.Duration
	interval time.Duration

	// cooldown เก็บในหน่วยความจำ: lastSent = เวลาที่แจ้งล่าสุดของ key (Schedule หรือชื่อ workflow),
	// suppressed = จำนวนที่ถูกกดไว้ตั้งแต่แจ้งครั้งก่อน
	lastSent   map[string]time.Time
	suppressed map[string]int
}

// NewService สร้าง Service จากแหล่งรายการ Run ผู้ส่ง และที่เก็บ cursor
func NewService(runs RunSource, notifier runalert.Notifier, cursor CursorStore, opts ...Option) *Service {
	s := &Service{
		runs: runs, notifier: notifier, cursor: cursor,
		now: time.Now, cooldown: DefaultCooldown, interval: DefaultInterval,
		lastSent: map[string]time.Time{}, suppressed: map[string]int{},
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Run poll ไปเรื่อยๆ จน ctx ถูกยกเลิก error ของแต่ละรอบ log ไว้แล้วลองใหม่รอบหน้า
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		if err := s.PollOnce(ctx); err != nil && ctx.Err() == nil {
			log.Printf("failure notify: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// PollOnce ตรวจหนึ่งรอบ: ไม่มี cursor = ตั้งเป็นตอนนี้แล้วจบ (ไม่แจ้งประวัติเก่า) มิฉะนั้นแจ้ง Run ที่จบหลัง
// cursor เรียงจากจบก่อน cursor ขยับเฉพาะตัวที่จัดการสำเร็จ
func (s *Service) PollOnce(ctx context.Context) error {
	cursor, ok, err := s.cursor.Load(ctx)
	if err != nil {
		return fmt.Errorf("load cursor: %w", err)
	}
	if !ok {
		return s.cursor.Save(ctx, s.now())
	}

	fresh, err := s.collect(ctx, cursor)
	if err != nil {
		return err
	}
	if len(fresh) == 0 {
		return nil
	}
	sort.Slice(fresh, func(i, j int) bool { return fresh[i].EndedAt.Before(*fresh[j].EndedAt) })

	if len(fresh) > MaxIndividual {
		if err := s.notifier.Notify(ctx, runalert.Event{Summary: true, Count: len(fresh), Since: cursor}); err != nil {
			return fmt.Errorf("notify summary: %w", err)
		}
		return s.cursor.Save(ctx, fresh[len(fresh)-1].EndedAt.Truncate(cursorPrecision))
	}

	for _, r := range fresh {
		key := cooldownKey(r)
		if last, seen := s.lastSent[key]; seen && s.now().Sub(last) < s.cooldown {
			s.suppressed[key]++
		} else {
			ev := s.event(ctx, r)
			ev.Suppressed = s.suppressed[key]
			if err := s.notifier.Notify(ctx, ev); err != nil {
				return fmt.Errorf("notify %s: %w", r.WorkflowID, err)
			}
			s.lastSent[key] = s.now()
			delete(s.suppressed, key)
		}
		if err := s.cursor.Save(ctx, r.EndedAt.Truncate(cursorPrecision)); err != nil {
			return fmt.Errorf("save cursor: %w", err)
		}
	}
	return nil
}

// collect ไล่รายการ Run ที่ล้มเหลว (ใหม่ไปเก่าตามเวลาเริ่ม) เก็บเฉพาะที่จบหลัง cursor
func (s *Service) collect(ctx context.Context, cursor time.Time) ([]workflow.RunSummary, error) {
	var fresh []workflow.RunSummary
	token := ""
	for page := 0; page < maxPages; page++ {
		p, err := s.runs.List(ctx, workflow.RunQuery{
			Filter:    workflow.RunFilter{Status: workflow.RunStatusFailed},
			PageSize:  pageSize,
			PageToken: token,
		})
		if err != nil {
			return nil, fmt.Errorf("list failed runs: %w", err)
		}
		reachedOld := false
		for _, r := range p.Runs {
			if r.EndedAt != nil && r.EndedAt.Truncate(cursorPrecision).After(cursor) {
				fresh = append(fresh, r)
			}
			if r.StartedAt.Before(cursor.Add(-lookback)) {
				reachedOld = true
			}
		}
		if reachedOld || p.NextPageToken == "" {
			break
		}
		token = p.NextPageToken
	}
	return fresh, nil
}

func (s *Service) event(ctx context.Context, r workflow.RunSummary) runalert.Event {
	ev := runalert.Event{
		WorkflowID: r.WorkflowID, RunID: r.RunID, WorkflowName: r.WorkflowName, ScheduleID: r.ScheduleID,
		Status: r.Status, StartedAt: r.StartedAt, EndedAt: *r.EndedAt,
	}
	if s.baseURL != "" {
		ev.URL = s.baseURL + "/workflow-runs/" + r.WorkflowID
	}
	// รายละเอียด step เป็นข้อมูลเสริม: ดึงไม่ได้ก็ยังแจ้งเตือนได้ ไม่ใช่เหตุให้ไม่ส่ง
	if d, err := s.runs.Get(ctx, r.WorkflowID); err == nil && d != nil {
		for _, st := range d.Steps {
			if st.Status == workflow.StatusFailed || (st.Status == "" && st.Error != "") {
				ev.FailedSteps = append(ev.FailedSteps, runalert.FailedStep{Index: st.StepIndex, BotName: st.BotName, Error: st.Error})
			}
		}
	}
	return ev
}

// generatedSuffix คือส่วนท้ายที่ระบบต่อให้ workflow ID ของ Run ที่สั่งเอง ("<ชื่อ>-<hex 32 ตัว>" ดู
// workflowrun.Service.Start)
var generatedSuffix = regexp.MustCompile(`-[0-9a-f]{32}$`)

// cooldownKey คือกลุ่มที่นับ cooldown ร่วมกัน: Schedule เดียวกัน หรือ Run ที่สั่งเองที่ชื่อเดียวกัน
// (workflow_name จาก API เป็นชนิด "Execute" เหมือนกันทุก Run จึงใช้ชื่อที่อยู่หน้า workflow ID แทน)
func cooldownKey(r workflow.RunSummary) string {
	if r.ScheduleID != "" {
		return "schedule:" + r.ScheduleID
	}
	return "workflow:" + generatedSuffix.ReplaceAllString(r.WorkflowID, "")
}

// MemoryCursor เก็บ cursor ในหน่วยความจำ (ใช้เมื่อไม่มีฐานข้อมูล และในเทสต์) หายเมื่อ restart
type MemoryCursor struct {
	mu sync.Mutex
	t  time.Time
	ok bool
}

// NewMemoryCursor สร้าง cursor ที่ยังไม่มีค่า
func NewMemoryCursor() *MemoryCursor { return &MemoryCursor{} }

// Load คืน cursor ที่เก็บไว้ ok=false ถ้ายังไม่เคย Save
func (m *MemoryCursor) Load(context.Context) (time.Time, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.t, m.ok, nil
}

// Save เก็บ cursor ใหม่
func (m *MemoryCursor) Save(_ context.Context, t time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.t, m.ok = t, true
	return nil
}
