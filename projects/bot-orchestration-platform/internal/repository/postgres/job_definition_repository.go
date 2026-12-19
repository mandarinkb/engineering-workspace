package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"bop/internal/domain/apperr"
	"bop/internal/domain/bot"
	"bop/internal/domain/jobdef"
)

// JobDefinitionRepository เก็บทะเบียน Job ในตาราง job_definitions — พฤติกรรมเหมือน
// memory.JobDefinitionRepository (ยืนยันด้วย contract test ชุดเดียวกันใน internal/repository)
type JobDefinitionRepository struct {
	db *pgxpool.Pool
}

var _ jobdef.Repository = (*JobDefinitionRepository)(nil)

const jobDefinitionColumns = `name, description, task_queue, config_schema,
	default_timeout_seconds, default_max_attempts, created_at, updated_at`

// NewJobDefinitionRepository ผูก repository เข้ากับ pool ที่ Connect เปิดไว้ (schema ต้อง Migrate แล้ว)
func NewJobDefinitionRepository(db *pgxpool.Pool) *JobDefinitionRepository {
	return &JobDefinitionRepository{db: db}
}

// List คืนทุกรายการ เรียงตามชื่อ
func (r *JobDefinitionRepository) List(ctx context.Context) ([]jobdef.Definition, error) {
	rows, err := r.db.Query(ctx, `SELECT `+jobDefinitionColumns+` FROM job_definitions ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("postgres: list job definitions: %w", err)
	}
	defer rows.Close()
	out := []jobdef.Definition{}
	for rows.Next() {
		d, err := scanJobDefinition(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: list job definitions: %w", err)
	}
	return out, nil
}

// Get คืนรายการตามชื่อ ไม่พบคืน apperr.ErrNotFound
func (r *JobDefinitionRepository) Get(ctx context.Context, name string) (*jobdef.Definition, error) {
	row := r.db.QueryRow(ctx, `SELECT `+jobDefinitionColumns+` FROM job_definitions WHERE name = $1`, name)
	d, err := scanJobDefinition(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.WrapNotFound(fmt.Errorf("job definition %q not found", name))
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// Upsert สร้างหรือแทนที่ทั้งก้อนด้วยคำสั่งเดียว รายการเดิมคง created_at ไว้ คืน created=true เมื่อเป็นแถวใหม่
// (xmax = 0 แปลว่าแถวถูก INSERT ใหม่ ไม่ใช่ UPDATE ผ่าน ON CONFLICT)
func (r *JobDefinitionRepository) Upsert(ctx context.Context, d jobdef.Definition) (bool, error) {
	schema, err := json.Marshal(nonNilSchema(d.ConfigSchema))
	if err != nil {
		return false, fmt.Errorf("postgres: encode config schema: %w", err)
	}
	var created bool
	err = r.db.QueryRow(ctx, `INSERT INTO job_definitions (`+jobDefinitionColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (name) DO UPDATE SET
			description = EXCLUDED.description, task_queue = EXCLUDED.task_queue,
			config_schema = EXCLUDED.config_schema,
			default_timeout_seconds = EXCLUDED.default_timeout_seconds,
			default_max_attempts = EXCLUDED.default_max_attempts,
			updated_at = EXCLUDED.updated_at
		RETURNING (xmax = 0)`,
		d.Name, d.Description, d.TaskQueue, schema, d.DefaultTimeoutSeconds, d.DefaultMaxAttempts, d.CreatedAt, d.UpdatedAt,
	).Scan(&created)
	if err != nil {
		return false, fmt.Errorf("postgres: upsert job definition %s: %w", d.Name, err)
	}
	return created, nil
}

// Delete ลบตามชื่อ ไม่พบคืน apperr.ErrNotFound
func (r *JobDefinitionRepository) Delete(ctx context.Context, name string) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM job_definitions WHERE name = $1`, name)
	if err != nil {
		return fmt.Errorf("postgres: delete job definition %s: %w", name, err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.WrapNotFound(fmt.Errorf("job definition %q not found", name))
	}
	return nil
}

func nonNilSchema(s []bot.ConfigField) []bot.ConfigField {
	if s == nil {
		return []bot.ConfigField{}
	}
	return s
}

func scanJobDefinition(row pgx.Row) (jobdef.Definition, error) {
	var d jobdef.Definition
	var schema []byte
	if err := row.Scan(&d.Name, &d.Description, &d.TaskQueue, &schema,
		&d.DefaultTimeoutSeconds, &d.DefaultMaxAttempts, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return jobdef.Definition{}, err
	}
	d.ConfigSchema = []bot.ConfigField{}
	if err := json.Unmarshal(schema, &d.ConfigSchema); err != nil {
		return jobdef.Definition{}, fmt.Errorf("postgres: decode config schema of %s: %w", d.Name, err)
	}
	return d, nil
}
