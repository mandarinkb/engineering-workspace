package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// FailureNotifyCursor เก็บ cursor ของการแจ้งเตือน Run ที่ล้มเหลว (failurenotify.CursorStore) ในตาราง
// failure_notify_cursor ที่มีแถวเดียว — schema ต้อง Migrate แล้ว
type FailureNotifyCursor struct {
	db *pgxpool.Pool
}

// NewFailureNotifyCursor ผูก cursor เข้ากับ pool ที่ Connect เปิดไว้
func NewFailureNotifyCursor(db *pgxpool.Pool) *FailureNotifyCursor {
	return &FailureNotifyCursor{db: db}
}

// Load คืนเวลาจบล่าสุดที่จัดการแล้ว ok=false ถ้ายังไม่เคยบันทึก
func (c *FailureNotifyCursor) Load(ctx context.Context) (time.Time, bool, error) {
	var t time.Time
	err := c.db.QueryRow(ctx, `SELECT last_ended_at FROM failure_notify_cursor`).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("postgres: load failure notify cursor: %w", err)
	}
	return t, true, nil
}

// Save บันทึก (แทนที่) เวลาจบล่าสุดที่จัดการแล้ว
func (c *FailureNotifyCursor) Save(ctx context.Context, t time.Time) error {
	_, err := c.db.Exec(ctx,
		`INSERT INTO failure_notify_cursor (id, last_ended_at) VALUES (true, $1)
		 ON CONFLICT (id) DO UPDATE SET last_ended_at = EXCLUDED.last_ended_at`, t)
	if err != nil {
		return fmt.Errorf("postgres: save failure notify cursor: %w", err)
	}
	return nil
}
