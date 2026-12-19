// mirror จาก internal/api/http/handler.go (workflowRunSummary/workflowRunDetail) และ
// internal/workflow/workflow.go (StepResult) — ผลลัพธ์จริงมาจาก Temporal Visibility API
// ไม่ใช่ database ของ BOP เอง (ดู TEMPORAL-MIGRATION-TODO.md) เก็บมาแค่เท่าที่ dashboard
// ต้องใช้แสดงผล ไม่ใช่ field ทั้งหมดที่ Temporal มีให้
export interface WorkflowRunSummary {
  workflow_id: string;
  run_id: string;
  workflow_name: string;
  // ค่าดิบจาก Temporal SDK เช่น "Running", "Completed" (เวอร์ชันเก่าเป็น
  // "WORKFLOW_EXECUTION_STATUS_RUNNING") — แปลงด้วย normalizeRunStatus ก่อนเทียบเสมอ
  status: string;
  started_at: string;
  ended_at?: string;
  // ID ของ Schedule ที่สั่ง run นี้ — backend ส่ง "" สำหรับ run ที่สั่งเองเสมอ ประกาศเป็น
  // optional เพื่อให้ข้อมูลตัวอย่างใน test เดิมที่ไม่สนเรื่อง Schedule ไม่ต้องใส่ field นี้
  schedule_id?: string;
}

// WorkflowRunPage คือ response ของ GET /workflow-runs — next_page_token ว่าง = หน้าสุดท้าย
export interface WorkflowRunPage {
  runs: WorkflowRunSummary[];
  next_page_token: string;
}

// WorkflowRunCount คือ response ของ GET /workflow-runs/count
export interface WorkflowRunCount {
  count: number;
}

// RunStatusFilter คือค่า status ที่ GET /workflow-runs กรองฝั่ง server ได้ ("" = ทุกสถานะ)
// "failed" รวม failed/terminated/timed out ไว้ด้วยกันตั้งแต่ backend
export type RunStatusFilter = "" | "running" | "completed" | "failed" | "canceled";

export interface WorkflowRunListParams {
  status?: RunStatusFilter;
  // กรองเฉพาะ run ของ Schedule นี้ ("" หรือไม่ระบุ = ทุก run รวมที่สั่งเอง)
  scheduleId?: string;
  // ไม่ระบุ = ค่าเริ่มต้นของ backend (50) สูงสุด 200
  pageSize?: number;
}

// RunStepStatus คือสถานะของ Step ใน Workflow ที่มี depends_on (backend ส่งมาเฉพาะโหมดนั้น)
export type RunStepStatus = "pending" | "running" | "succeeded" | "failed" | "skipped";

export interface StepResult {
  step_index: number;
  bot_name: string;
  summary?: string;
  error?: string;
  // ฟิลด์ข้างล่างมีเฉพาะผลของ Workflow ที่มี depends_on — ผลของ Run สายตรง (รวม Run เก่าทั้งหมด) ไม่มี:
  // ไม่มี status = derive จาก error, ไม่มี depends_on = รอ Step ก่อนหน้า (ดู lib/pipeline.ts)
  status?: RunStepStatus;
  depends_on?: number[];
  // index ของ Step ที่ล้มเหลวจริงอันเป็นต้นเหตุ (เฉพาะ status "skipped")
  skipped_because?: number;
}

export interface WorkflowRunDetail extends WorkflowRunSummary {
  // null ตอน run ยังไม่มี step ไหนรันเสร็จ (Go ส่ง nil slice ออกมาเป็น JSON null)
  steps: StepResult[] | null;
}
