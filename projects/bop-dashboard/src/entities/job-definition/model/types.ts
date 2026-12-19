// ช่อง config หนึ่งช่องของ Job (รูปเดียวกับ ConfigField ของ Bot แต่ประกาศแยกเพราะ slice ชั้น entities import กันไม่ได้)
export type JobConfigFieldType = "text" | "url";

export interface JobConfigField {
  key: string;
  label: string;
  type: JobConfigFieldType;
  required: boolean;
}

// JobDefinition คือ Job หนึ่งรายการในทะเบียน (mirror จาก GET /job-definitions ของ backend ดู
// docs/specs/job-registry.md) — workers_online คือจำนวน worker ที่ดึงคิวของมันอยู่ null = ไม่ทราบ
// (ถาม Temporal ไม่ได้ หรือ response ของ PUT ซึ่งไม่มี field นี้)
export interface JobDefinition {
  name: string;
  description: string;
  task_queue: string;
  config_schema: JobConfigField[];
  default_timeout_seconds?: number;
  default_max_attempts?: number;
  created_at: string;
  updated_at: string;
  workers_online?: number | null;
}

// body ของ PUT /job-definitions/{name} (ชื่ออยู่ใน path) — แทนที่ทั้งก้อน
export interface PutJobDefinitionBody {
  description: string;
  task_queue: string;
  config_schema: JobConfigField[];
  default_timeout_seconds?: number;
  default_max_attempts?: number;
}

// body ของ POST /job-definitions/{name}/runs
export interface RunJobBody {
  config: Record<string, string>;
  timeout_seconds?: number;
  max_attempts?: number;
}

export interface RunJobResult {
  workflow_id: string;
  run_id: string;
}
