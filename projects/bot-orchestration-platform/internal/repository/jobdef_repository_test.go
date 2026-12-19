package repository_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"bop/internal/domain/apperr"
	"bop/internal/domain/bot"
	"bop/internal/domain/jobdef"
	"bop/internal/repository/memory"
	"bop/internal/repository/postgres"
)

func TestJobDefinitionRepositoryContract_Memory(t *testing.T) {
	runJobDefinitionContract(t, func(*testing.T) jobdef.Repository { return memory.NewJobDefinitionRepository() })
}

func TestJobDefinitionRepositoryContract_Postgres(t *testing.T) {
	url := testDatabaseURL(t)
	runJobDefinitionContract(t, func(t *testing.T) jobdef.Repository {
		db := openCleanDatabase(t, url)
		if _, err := db.Exec(context.Background(), "TRUNCATE job_definitions"); err != nil {
			t.Fatalf("truncate job_definitions: %v", err)
		}
		return postgres.NewJobDefinitionRepository(db)
	})
}

var jdT0 = time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

func jdSample(name string) jobdef.Definition {
	timeout, attempts := 120, 5
	return jobdef.Definition{
		Name: name, Description: "d-" + name, TaskQueue: "q-" + name,
		ConfigSchema: []bot.ConfigField{
			{Key: "report_id", Label: "Report ID", Type: bot.ConfigFieldText, Required: true},
			{Key: "callback_url", Label: "Callback", Type: bot.ConfigFieldURL},
		},
		DefaultTimeoutSeconds: &timeout, DefaultMaxAttempts: &attempts,
		CreatedAt: jdT0, UpdatedAt: jdT0,
	}
}

func runJobDefinitionContract(t *testing.T, newRepo func(*testing.T) jobdef.Repository) {
	ctx := context.Background()

	t.Run("ว่างเปล่า List ได้ slice ว่างไม่ใช่ nil", func(t *testing.T) {
		got, err := newRepo(t).List(ctx)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("List = (%#v, %v), want empty non-nil slice", got, err)
		}
	})

	t.Run("Upsert รายการใหม่แล้ว Get ได้ครบทุก field", func(t *testing.T) {
		repo := newRepo(t)
		want := jdSample("alpha")
		created, err := repo.Upsert(ctx, want)
		if err != nil || !created {
			t.Fatalf("Upsert = (%v, %v), want (true, nil)", created, err)
		}
		got, err := repo.Get(ctx, "alpha")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if !reflect.DeepEqual(*got, want) {
			t.Errorf("Get =\n%+v\nwant\n%+v", *got, want)
		}
	})

	t.Run("Upsert รายการเดิมแทนที่ทั้งก้อนแต่คง CreatedAt", func(t *testing.T) {
		repo := newRepo(t)
		if _, err := repo.Upsert(ctx, jdSample("alpha")); err != nil {
			t.Fatal(err)
		}
		next := jobdef.Definition{Name: "alpha", Description: "new", TaskQueue: "q2", UpdatedAt: jdT0.Add(time.Hour), CreatedAt: jdT0.Add(time.Hour)}
		created, err := repo.Upsert(ctx, next)
		if err != nil || created {
			t.Fatalf("Upsert = (%v, %v), want (false, nil)", created, err)
		}
		got, _ := repo.Get(ctx, "alpha")
		if got.ConfigSchema == nil {
			t.Error("an empty schema must come back as an empty slice, not nil")
		}
		if got.Description != "new" || got.TaskQueue != "q2" || len(got.ConfigSchema) != 0 || got.DefaultTimeoutSeconds != nil || got.DefaultMaxAttempts != nil {
			t.Errorf("fields should be fully replaced, got %+v", *got)
		}
		if !got.CreatedAt.Equal(jdT0) || !got.UpdatedAt.Equal(jdT0.Add(time.Hour)) {
			t.Errorf("CreatedAt=%v UpdatedAt=%v, want created kept and updated moved", got.CreatedAt, got.UpdatedAt)
		}
	})

	t.Run("Get ที่ไม่มีคือ ErrNotFound", func(t *testing.T) {
		if _, err := newRepo(t).Get(ctx, "nope"); !errors.Is(err, apperr.ErrNotFound) {
			t.Fatalf("Get error = %v, want ErrNotFound", err)
		}
	})

	t.Run("List เรียงตามชื่อ", func(t *testing.T) {
		repo := newRepo(t)
		for _, n := range []string{"charlie", "alpha", "bravo"} {
			if _, err := repo.Upsert(ctx, jdSample(n)); err != nil {
				t.Fatal(err)
			}
		}
		got, err := repo.List(ctx)
		if err != nil || len(got) != 3 || got[0].Name != "alpha" || got[1].Name != "bravo" || got[2].Name != "charlie" {
			t.Fatalf("List = (%v, %v), want alpha, bravo, charlie", got, err)
		}
	})

	t.Run("Delete ลบจริง และลบซ้ำหรือที่ไม่มีคือ ErrNotFound", func(t *testing.T) {
		repo := newRepo(t)
		if _, err := repo.Upsert(ctx, jdSample("alpha")); err != nil {
			t.Fatal(err)
		}
		if err := repo.Delete(ctx, "alpha"); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if _, err := repo.Get(ctx, "alpha"); !errors.Is(err, apperr.ErrNotFound) {
			t.Errorf("Get after delete = %v, want ErrNotFound", err)
		}
		if err := repo.Delete(ctx, "alpha"); !errors.Is(err, apperr.ErrNotFound) {
			t.Errorf("second Delete = %v, want ErrNotFound", err)
		}
	})

	t.Run("แก้ค่าที่คืนออกไปไม่กระทบของที่เก็บ", func(t *testing.T) {
		repo := newRepo(t)
		if _, err := repo.Upsert(ctx, jdSample("alpha")); err != nil {
			t.Fatal(err)
		}
		got, _ := repo.Get(ctx, "alpha")
		got.ConfigSchema[0].Label = "mutated"
		*got.DefaultTimeoutSeconds = 1
		again, _ := repo.Get(ctx, "alpha")
		if again.ConfigSchema[0].Label != "Report ID" || *again.DefaultTimeoutSeconds != 120 {
			t.Errorf("stored value changed through a returned copy: %+v", *again)
		}
	})
}
