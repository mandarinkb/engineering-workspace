-- ทะเบียน Job (docs/specs/job-registry.md): งานชนิดหนึ่งที่ container ภายนอกทำได้ ลงทะเบียน/แก้ได้ขณะระบบรัน
-- config_schema เก็บเป็น jsonb (รายการ {key,label,type,required}) default_* เป็น NULL = ใช้ค่ากลางของระบบ
CREATE TABLE job_definitions (
    name                    text        PRIMARY KEY,
    description             text        NOT NULL DEFAULT '',
    task_queue              text        NOT NULL,
    config_schema           jsonb       NOT NULL DEFAULT '[]',
    default_timeout_seconds integer,
    default_max_attempts    integer,
    created_at              timestamptz NOT NULL,
    updated_at              timestamptz NOT NULL
);
