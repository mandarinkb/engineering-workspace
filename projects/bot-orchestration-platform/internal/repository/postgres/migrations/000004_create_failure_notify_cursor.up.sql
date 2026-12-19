-- cursor ของการแจ้งเตือน Workflow Run ที่ล้มเหลว (docs/specs/run-failure-webhook.md): เวลาจบของ Run ล่าสุดที่
-- จัดการแล้ว เก็บไว้ให้อยู่รอดข้าม restart แถวเดียวเสมอ (id เป็น boolean ที่ต้องเป็น true เท่านั้น)
CREATE TABLE failure_notify_cursor (
    id            boolean     PRIMARY KEY DEFAULT true CHECK (id),
    last_ended_at timestamptz NOT NULL
);
