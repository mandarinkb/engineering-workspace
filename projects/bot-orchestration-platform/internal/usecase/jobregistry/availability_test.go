package jobregistry_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bop/internal/domain/apperr"
	"bop/internal/domain/jobdef"
	"bop/internal/repository/memory"
	"bop/internal/usecase/jobregistry"
)

// fakeProbe ตอบจำนวน poller ตามคิวที่ตั้งไว้ และนับจำนวนครั้งที่ถูกถามต่อคิว
type fakeProbe struct {
	mu     sync.Mutex
	counts map[string]int
	err    error
	calls  map[string]*atomic.Int32
}

func newProbe(counts map[string]int) *fakeProbe {
	return &fakeProbe{counts: counts, calls: map[string]*atomic.Int32{}}
}

func (p *fakeProbe) PollerCount(_ context.Context, queue string) (int, error) {
	p.mu.Lock()
	c, ok := p.calls[queue]
	if !ok {
		c = &atomic.Int32{}
		p.calls[queue] = c
	}
	p.mu.Unlock()
	c.Add(1)
	if p.err != nil {
		return 0, p.err
	}
	return p.counts[queue], nil
}

func (p *fakeProbe) callsFor(queue string) int32 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.calls[queue]; ok {
		return c.Load()
	}
	return 0
}

func serviceWithProbe(t *testing.T, probe jobdef.WorkerProbe) (*jobregistry.Service, *time.Time) {
	t.Helper()
	now := t0
	svc := jobregistry.NewService(
		memory.NewJobDefinitionRepository(),
		func() []string { return []string{"http-status-checker"} },
		jobregistry.WithClock(func() time.Time { return now }),
		jobregistry.WithWorkerProbe(probe),
	)
	for name, q := range map[string]string{"alpha": "q-alpha", "bravo": "q-bravo", "charlie": "q-alpha"} {
		in := input()
		in.TaskQueue = q
		if _, _, err := svc.Upsert(context.Background(), name, in); err != nil {
			t.Fatal(err)
		}
	}
	return svc, &now
}

func TestListWithStatus_ReportsPollersPerQueueAndAsksEachQueueOnce(t *testing.T) {
	probe := newProbe(map[string]int{"q-alpha": 2, "q-bravo": 0})
	svc, _ := serviceWithProbe(t, probe)

	got, err := svc.ListWithStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	online := map[string]*int{}
	for _, s := range got {
		online[s.Name] = s.WorkersOnline
	}
	if online["alpha"] == nil || *online["alpha"] != 2 || online["charlie"] == nil || *online["charlie"] != 2 {
		t.Errorf("alpha and charlie share q-alpha and should both show 2 workers, got %v %v", online["alpha"], online["charlie"])
	}
	if online["bravo"] == nil || *online["bravo"] != 0 {
		t.Errorf("bravo should show 0 workers, got %v", online["bravo"])
	}
	if probe.callsFor("q-alpha") != 1 {
		t.Errorf("a queue shared by two jobs must be asked once, asked %d times", probe.callsFor("q-alpha"))
	}
}

func TestWorkersOnline_IsCachedForTenSecondsThenRefreshed(t *testing.T) {
	probe := newProbe(map[string]int{"q-alpha": 1})
	svc, now := serviceWithProbe(t, probe)
	ctx := context.Background()

	svc.WorkersOnline(ctx, "q-alpha")
	svc.WorkersOnline(ctx, "q-alpha")
	if probe.callsFor("q-alpha") != 1 {
		t.Fatalf("second call within the TTL must use the cache, probe asked %d times", probe.callsFor("q-alpha"))
	}
	*now = t0.Add(11 * time.Second)
	probe.mu.Lock()
	probe.counts["q-alpha"] = 3
	probe.mu.Unlock()
	if got := svc.WorkersOnline(ctx, "q-alpha"); got == nil || *got != 3 {
		t.Errorf("after the TTL the fresh value should be returned, got %v", got)
	}
}

func TestWorkersOnline_UnknownWhenTheProbeFailsOrIsMissing(t *testing.T) {
	probe := newProbe(map[string]int{"q-alpha": 1})
	probe.err = errors.New("temporal down")
	svc, _ := serviceWithProbe(t, probe)
	if got := svc.WorkersOnline(context.Background(), "q-alpha"); got != nil {
		t.Errorf("a failing probe must report unknown (nil), got %d", *got)
	}
	got, err := svc.ListWithStatus(context.Background())
	if err != nil {
		t.Fatalf("a failing probe must not fail the listing, got %v", err)
	}
	for _, s := range got {
		if s.WorkersOnline != nil {
			t.Errorf("%s: workers_online should be unknown", s.Name)
		}
	}

	noProbe, _ := newService()
	if noProbe.WorkersOnline(context.Background(), "q") != nil {
		t.Error("without a probe the answer is always unknown")
	}
}

func TestCheckWorkers_RefusesOnlyWhenKnownToBeZero(t *testing.T) {
	ctx := context.Background()
	probe := newProbe(map[string]int{"q-alpha": 1, "q-bravo": 0})
	svc, now := serviceWithProbe(t, probe)
	alpha, _ := svc.Get(ctx, "alpha")
	bravo, _ := svc.Get(ctx, "bravo")

	if err := svc.CheckWorkers(ctx, *alpha); err != nil {
		t.Errorf("a queue with a worker must pass, got %v", err)
	}
	err := svc.CheckWorkers(ctx, *bravo)
	if !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("a queue with no worker must be refused with ErrConflict, got %v", err)
	}

	probe.err = errors.New("temporal down")
	*now = t0.Add(time.Minute) // พ้นแคช
	if err := svc.CheckWorkers(ctx, *bravo); err != nil {
		t.Errorf("when availability is unknown the run must not be blocked, got %v", err)
	}
}
