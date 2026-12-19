package jobregistry_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"bop/internal/domain/apperr"
	"bop/internal/domain/bot"
	"bop/internal/repository/memory"
	"bop/internal/usecase/jobregistry"
)

var t0 = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

func newService() (*jobregistry.Service, *time.Time) {
	now := t0
	svc := jobregistry.NewService(
		memory.NewJobDefinitionRepository(),
		func() []string { return []string{"http-status-checker"} },
		jobregistry.WithClock(func() time.Time { return now }),
	)
	return svc, &now
}

func input() jobregistry.Input {
	return jobregistry.Input{
		Description: "ส่งรายงาน",
		TaskQueue:   "report-queue",
		ConfigSchema: []bot.ConfigField{
			{Key: "report_id", Label: "Report ID", Type: bot.ConfigFieldText, Required: true},
		},
	}
}

func TestUpsert_CreatesThenUpdatesAndKeepsCreatedAt(t *testing.T) {
	ctx := context.Background()
	svc, now := newService()

	def, created, err := svc.Upsert(ctx, "send-report", input())
	if err != nil || !created {
		t.Fatalf("Upsert = (%v, %v), want created", created, err)
	}
	if def.Name != "send-report" || !def.CreatedAt.Equal(t0) || !def.UpdatedAt.Equal(t0) {
		t.Errorf("def = %+v", def)
	}

	*now = t0.Add(time.Hour)
	in := input()
	in.TaskQueue = "report-queue-2"
	def, created, err = svc.Upsert(ctx, "send-report", in)
	if err != nil || created {
		t.Fatalf("second Upsert = (%v, %v), want update", created, err)
	}
	if def.TaskQueue != "report-queue-2" || !def.CreatedAt.Equal(t0) || !def.UpdatedAt.Equal(t0.Add(time.Hour)) {
		t.Errorf("def = %+v, want new queue, created kept, updated moved", def)
	}
}

func TestUpsert_InvalidInputIsErrInvalidAndNothingIsStored(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService()

	in := input()
	in.TaskQueue = "bop-workflows"
	_, _, err := svc.Upsert(ctx, "send-report", in)
	if !errors.Is(err, apperr.ErrInvalid) || !strings.Contains(err.Error(), "task_queue") {
		t.Fatalf("err = %v, want ErrInvalid mentioning task_queue", err)
	}
	_, _, err = svc.Upsert(ctx, "Bad Name", input())
	if !errors.Is(err, apperr.ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid for a bad name", err)
	}
	if list, _ := svc.List(ctx); len(list) != 0 {
		t.Errorf("rejected input must not be stored, got %v", list)
	}
}

func TestUpsert_NameOfABuiltInBotIsAConflict(t *testing.T) {
	_, _, err := func() (any, bool, error) {
		svc, _ := newService()
		return svc.Upsert(context.Background(), "http-status-checker", input())
	}()
	if !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
}

func TestGetListDelete(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService()
	for _, n := range []string{"bravo", "alpha"} {
		if _, _, err := svc.Upsert(ctx, n, input()); err != nil {
			t.Fatal(err)
		}
	}
	list, err := svc.List(ctx)
	if err != nil || len(list) != 2 || list[0].Name != "alpha" {
		t.Fatalf("List = (%v, %v)", list, err)
	}
	if _, err := svc.Get(ctx, "nope"); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Get missing = %v, want ErrNotFound", err)
	}
	if err := svc.Delete(ctx, "alpha"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := svc.Delete(ctx, "alpha"); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Delete twice = %v, want ErrNotFound", err)
	}
}
