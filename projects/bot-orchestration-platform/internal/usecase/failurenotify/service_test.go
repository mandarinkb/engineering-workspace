package failurenotify_test

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"testing"
	"time"

	"bop/internal/domain/runalert"
	"bop/internal/domain/workflow"
	"bop/internal/usecase/failurenotify"
)

var t0 = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

// fakeRuns คืนรายการ Run ที่ล้มเหลวเรียงตามเวลาเริ่มจากใหม่ไปเก่า แบ่งหน้าละ pageSize ตัวเหมือน engine จริง
type fakeRuns struct {
	runs    []workflow.RunSummary
	details map[string]*workflow.RunDetail
	listErr error
	pages   int
}

func (f *fakeRuns) List(_ context.Context, q workflow.RunQuery) (workflow.RunPage, error) {
	f.pages++
	if f.listErr != nil {
		return workflow.RunPage{}, f.listErr
	}
	if q.Filter.Status != workflow.RunStatusFailed {
		return workflow.RunPage{}, errors.New("service must only ask for failed runs")
	}
	sorted := append([]workflow.RunSummary(nil), f.runs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].StartedAt.After(sorted[j].StartedAt) })
	start := 0
	if q.PageToken != "" {
		if _, err := fmt.Sscanf(q.PageToken, "%d", &start); err != nil {
			return workflow.RunPage{}, err
		}
	}
	end := min(start+q.PageSize, len(sorted))
	page := workflow.RunPage{Runs: sorted[start:end]}
	if end < len(sorted) {
		page.NextPageToken = fmt.Sprint(end)
	}
	return page, nil
}

func (f *fakeRuns) Get(_ context.Context, id string) (*workflow.RunDetail, error) {
	if d, ok := f.details[id]; ok {
		return d, nil
	}
	return nil, errors.New("not found")
}

type fakeNotifier struct {
	events []runalert.Event
	failOn int // 1-based ลำดับการเรียกที่ให้ error (0 = ไม่ error)
	calls  int
}

func (n *fakeNotifier) Notify(_ context.Context, e runalert.Event) error {
	n.calls++
	if n.failOn != 0 && n.calls == n.failOn {
		return errors.New("webhook down")
	}
	n.events = append(n.events, e)
	return nil
}

func failedRun(id string, started, ended time.Time, scheduleID string) workflow.RunSummary {
	e := ended
	return workflow.RunSummary{WorkflowID: id, RunID: "r-" + id, WorkflowName: "wf", Status: "Failed", StartedAt: started, EndedAt: &e, ScheduleID: scheduleID}
}

type env struct {
	runs     *fakeRuns
	notifier *fakeNotifier
	cursor   *failurenotify.MemoryCursor
	now      time.Time
	svc      *failurenotify.Service
}

func newEnv(t *testing.T, opts ...failurenotify.Option) *env {
	t.Helper()
	e := &env{runs: &fakeRuns{details: map[string]*workflow.RunDetail{}}, notifier: &fakeNotifier{}, cursor: failurenotify.NewMemoryCursor(), now: t0}
	all := append([]failurenotify.Option{failurenotify.WithClock(func() time.Time { return e.now }), failurenotify.WithBaseURL("http://dash")}, opts...)
	e.svc = failurenotify.NewService(e.runs, e.notifier, e.cursor, all...)
	return e
}

func (e *env) poll(t *testing.T) error {
	t.Helper()
	return e.svc.PollOnce(context.Background())
}

func TestPollOnce_FirstRunSetsCursorWithoutNotifyingHistory(t *testing.T) {
	e := newEnv(t)
	e.runs.runs = []workflow.RunSummary{failedRun("old", t0.Add(-2*time.Hour), t0.Add(-time.Hour), "s")}

	if err := e.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(e.notifier.events) != 0 {
		t.Fatalf("history must not be notified, got %d events", len(e.notifier.events))
	}
	if got, ok, _ := e.cursor.Load(context.Background()); !ok || !got.Equal(t0) {
		t.Errorf("cursor = %v (ok=%v), want %v", got, ok, t0)
	}
}

func TestPollOnce_NotifiesOnlyRunsEndedAfterCursorOldestFirstAndNeverTwice(t *testing.T) {
	e := newEnv(t)
	_ = e.poll(t) // ตั้ง cursor = t0
	e.runs.runs = []workflow.RunSummary{
		failedRun("before", t0.Add(-10*time.Minute), t0.Add(-5*time.Minute), "s"), // จบก่อน cursor
		failedRun("b", t0.Add(2*time.Minute), t0.Add(3*time.Minute), "s2"),
		failedRun("a", t0.Add(1*time.Minute), t0.Add(2*time.Minute), "s1"),
	}
	e.runs.details["a"] = &workflow.RunDetail{Steps: []workflow.StepResult{
		{StepIndex: 0, BotName: "ok"},
		{StepIndex: 1, BotName: "http-status-checker", Error: "connection refused"},
	}}
	e.now = t0.Add(4 * time.Minute)

	if err := e.poll(t); err != nil {
		t.Fatal(err)
	}
	if got := ids(e.notifier.events); got != "a,b" {
		t.Fatalf("notified %q, want a,b (oldest first, not the run that ended before the cursor)", got)
	}
	if fs := e.notifier.events[0].FailedSteps; len(fs) != 1 || fs[0].Index != 1 || fs[0].BotName != "http-status-checker" || fs[0].Error != "connection refused" {
		t.Errorf("failed steps = %+v", fs)
	}
	if u := e.notifier.events[0].URL; u != "http://dash/workflow-runs/a" {
		t.Errorf("url = %q", u)
	}

	if err := e.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(e.notifier.events) != 2 {
		t.Errorf("second poll must not resend, got %d events", len(e.notifier.events))
	}
}

func TestPollOnce_SkipsRunsThatAreStillRunningOrHaveNoEndTime(t *testing.T) {
	e := newEnv(t)
	_ = e.poll(t)
	e.runs.runs = []workflow.RunSummary{{WorkflowID: "open", RunID: "r", StartedAt: t0.Add(time.Minute)}}
	if err := e.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(e.notifier.events) != 0 {
		t.Errorf("a run without an end time must not be notified")
	}
}

func TestPollOnce_FindsRunStartedBeforeCursorButEndedAfterIt(t *testing.T) {
	// Temporal เรียงตามเวลาเริ่ม: Run ที่เริ่มนานแล้วแต่เพิ่งล้มต้องไม่ถูกมองข้าม
	e := newEnv(t)
	_ = e.poll(t)
	e.runs.runs = []workflow.RunSummary{failedRun("long", t0.Add(-30*time.Minute), t0.Add(time.Minute), "s")}
	e.now = t0.Add(2 * time.Minute)
	if err := e.poll(t); err != nil {
		t.Fatal(err)
	}
	if got := ids(e.notifier.events); got != "long" {
		t.Errorf("notified %q, want long", got)
	}
}

func TestPollOnce_FailedSendKeepsCursorAndRetriesNextPoll(t *testing.T) {
	e := newEnv(t)
	_ = e.poll(t)
	e.runs.runs = []workflow.RunSummary{
		failedRun("a", t0.Add(time.Minute), t0.Add(2*time.Minute), "s1"),
		failedRun("b", t0.Add(3*time.Minute), t0.Add(4*time.Minute), "s2"),
	}
	e.notifier.failOn = 2 // a ส่งสำเร็จ b ล้ม
	e.now = t0.Add(5 * time.Minute)

	if err := e.poll(t); err == nil {
		t.Fatal("expected the failed send to be reported")
	}
	if got, _, _ := e.cursor.Load(context.Background()); !got.Equal(t0.Add(2 * time.Minute)) {
		t.Fatalf("cursor = %v, want the end time of the last successful send", got)
	}

	if err := e.poll(t); err != nil {
		t.Fatal(err)
	}
	if got := ids(e.notifier.events); got != "a,b" {
		t.Errorf("after retry notified %q, want a,b with no duplicate of a", got)
	}
}

func TestPollOnce_ListErrorDoesNotMoveCursor(t *testing.T) {
	e := newEnv(t)
	_ = e.poll(t)
	e.runs.listErr = errors.New("temporal down")
	e.now = t0.Add(time.Hour)
	if err := e.poll(t); err == nil {
		t.Fatal("expected error")
	}
	if got, _, _ := e.cursor.Load(context.Background()); !got.Equal(t0) {
		t.Errorf("cursor moved to %v on error", got)
	}
}

func TestPollOnce_SendsOneSummaryWhenTooManyRunsWait(t *testing.T) {
	e := newEnv(t)
	_ = e.poll(t)
	for i := 0; i < failurenotify.MaxIndividual+5; i++ {
		e.runs.runs = append(e.runs.runs, failedRun(fmt.Sprint("r", i), t0.Add(time.Duration(i+1)*time.Second), t0.Add(time.Duration(i+2)*time.Second), fmt.Sprint("s", i)))
	}
	e.now = t0.Add(time.Hour)
	if err := e.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(e.notifier.events) != 1 || !e.notifier.events[0].Summary || e.notifier.events[0].Count != failurenotify.MaxIndividual+5 {
		t.Fatalf("want one summary of %d runs, got %+v", failurenotify.MaxIndividual+5, e.notifier.events)
	}
	if err := e.poll(t); err != nil || len(e.notifier.events) != 1 {
		t.Errorf("summary must not repeat (err=%v events=%d)", err, len(e.notifier.events))
	}
}

func TestPollOnce_CooldownSuppressesRepeatsOfTheSameScheduleAndCountsThem(t *testing.T) {
	e := newEnv(t, failurenotify.WithCooldown(10*time.Minute))
	_ = e.poll(t)
	e.runs.runs = []workflow.RunSummary{
		failedRun("a", t0.Add(1*time.Minute), t0.Add(1*time.Minute+time.Second), "s1"),
		failedRun("b", t0.Add(2*time.Minute), t0.Add(2*time.Minute+time.Second), "s1"), // ซ้ำ schedule เดิมในช่วง cooldown
		failedRun("c", t0.Add(3*time.Minute), t0.Add(3*time.Minute+time.Second), "s2"), // schedule อื่น ไม่ถูกกด
	}
	e.now = t0.Add(4 * time.Minute)
	if err := e.poll(t); err != nil {
		t.Fatal(err)
	}
	if got := ids(e.notifier.events); got != "a,c" {
		t.Fatalf("notified %q, want a,c (b suppressed)", got)
	}

	// หลังพ้น cooldown ความล้มเหลวถัดไปของ s1 ถูกแจ้ง พร้อมบอกว่ามี 1 ตัวที่ถูกกดไว้
	e.runs.runs = append(e.runs.runs, failedRun("d", t0.Add(20*time.Minute), t0.Add(20*time.Minute+time.Second), "s1"))
	e.now = t0.Add(21 * time.Minute)
	if err := e.poll(t); err != nil {
		t.Fatal(err)
	}
	last := e.notifier.events[len(e.notifier.events)-1]
	if last.WorkflowID != "d" || last.Suppressed != 1 {
		t.Errorf("last event = %s suppressed=%d, want d with 1 suppressed", last.WorkflowID, last.Suppressed)
	}
}

// microCursor จำลอง PostgreSQL ที่เก็บเวลาละเอียดแค่ไมโครวินาที (Temporal ให้เวลาจบละเอียดระดับนาโนวินาที)
type microCursor struct{ *failurenotify.MemoryCursor }

func (m microCursor) Save(ctx context.Context, t time.Time) error {
	return m.MemoryCursor.Save(ctx, t.Truncate(time.Microsecond))
}

func TestPollOnce_DoesNotResendWhenCursorStorageHasCoarserPrecision(t *testing.T) {
	// regression: cursor ที่ถูกปัดเศษลงตอนเก็บ ทำให้ Run เดิมดูเหมือนจบ "หลัง" cursor แล้วถูกแจ้งซ้ำทุกรอบ
	e := newEnv(t)
	e.cursor = nil
	mc := microCursor{failurenotify.NewMemoryCursor()}
	// cooldown ต้องปิด ไม่งั้นการแจ้งซ้ำของ Schedule เดิมถูกกดไว้จนเทสต์นี้แยกบั๊กไม่ออก
	e.svc = failurenotify.NewService(e.runs, e.notifier, mc,
		failurenotify.WithClock(func() time.Time { return e.now }), failurenotify.WithBaseURL("http://dash"), failurenotify.WithCooldown(0))
	_ = e.poll(t)
	e.runs.runs = []workflow.RunSummary{failedRun("a", t0.Add(time.Minute), t0.Add(2*time.Minute+999*time.Nanosecond), "s")}
	e.now = t0.Add(3 * time.Minute)
	for i := 0; i < 3; i++ {
		if err := e.poll(t); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.notifier.events) != 1 {
		t.Errorf("notified %d times, want exactly 1", len(e.notifier.events))
	}
}

func TestPollOnce_CooldownKeyForAdHocRunsIsTheWorkflowNameNotTheWorkflowType(t *testing.T) {
	// Run ที่สั่งเองไม่มี schedule และ workflow_name ที่ API ให้มาเป็นชนิด "Execute" เหมือนกันทุกตัว: ต้องแยกตามชื่อที่อยู่หน้า workflow ID
	e := newEnv(t, failurenotify.WithCooldown(10*time.Minute))
	_ = e.poll(t)
	hash := "0123456789abcdef0123456789abcdef"
	mk := func(id string, minute int) workflow.RunSummary {
		r := failedRun(id, t0.Add(time.Duration(minute)*time.Minute), t0.Add(time.Duration(minute)*time.Minute+time.Second), "")
		r.WorkflowName = "Execute"
		return r
	}
	e.runs.runs = []workflow.RunSummary{mk("backup-"+hash, 1), mk("report-"+hash, 2), mk("backup-"+hash+"x", 3)}
	e.runs.runs[2].WorkflowID = "backup-ffffffffffffffffffffffffffffffff"
	e.now = t0.Add(4 * time.Minute)
	if err := e.poll(t); err != nil {
		t.Fatal(err)
	}
	if len(e.notifier.events) != 2 {
		t.Fatalf("want backup and report notified, second backup suppressed; got %d events", len(e.notifier.events))
	}
}

func ids(events []runalert.Event) string {
	s := ""
	for i, e := range events {
		if i > 0 {
			s += ","
		}
		s += e.WorkflowID
	}
	return s
}
