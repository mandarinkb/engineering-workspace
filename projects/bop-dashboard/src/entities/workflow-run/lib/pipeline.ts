import type { StepResult } from "../model/types";
import { normalizeRunStatus } from "./run-status";

// ข้อจำกัดสำคัญที่ต้องรู้ก่อนอ่านไฟล์นี้: StepResult (mirror จาก internal/workflow/
// workflow.go ฝั่ง Go) ไม่มี field สถานะของตัวเอง มีแค่ step_index/bot_name/summary?/
// error? — "steps" array ที่ backend คืนมามีแค่ step ที่ "รันเสร็จแล้ว" เท่านั้น (ทั้ง
// สำเร็จและล้มเหลว) ไม่มีวันเห็น step ที่ยังไม่ถึงคิวเลย และไม่มี field บอก "ทั้งหมดกี่
// step" ด้วย — ทำให้ pipeline นี้ render ได้แค่ 2 อย่าง: (1) step ที่รันไปแล้วจริง
// (derive สถานะจาก error: มี error → failed, ไม่มี → succeeded) (2) node พิเศษท้ายสุด
// แสดงว่า "กำลังทำงานอยู่" ถ้า workflow ทั้งก้อนยังไม่จบ — **ไม่เดา** step ที่ยังไม่ถึงคิว
// เพราะไม่มีข้อมูลจริงรองรับเลย (ดู K8S-JOB-HYBRID-EXECUTION-TODO.md/PHASE3-DASHBOARD-TODO.md
// สำหรับ context เต็มๆ ว่าทำไมถึงเป็นข้อจำกัดที่ยอมรับไว้)
export type PipelineNodeStatus = "succeeded" | "failed" | "running";

export interface PipelineNodeData {
  stepIndex: number;
  botName: string;
  status: PipelineNodeStatus;
  summary?: string;
  error?: string;
}


export function buildPipelineNodes(steps: StepResult[], runStatus: string): PipelineNodeData[] {
  const nodes: PipelineNodeData[] = steps.map((step) => ({
    stepIndex: step.step_index,
    botName: step.bot_name,
    status: step.error ? "failed" : "succeeded",
    summary: step.summary,
    error: step.error,
  }));

  if (normalizeRunStatus(runStatus) === "running") {
    nodes.push({
      stepIndex: steps.length,
      botName: "กำลังทำงาน...",
      status: "running",
    });
  }

  return nodes;
}

// ---- Workflow ที่มี depends_on (กราฟแตกแขนง) -------------------------------------------------
// Backend ส่งผลของ Workflow แบบนี้พร้อม status ครบทุก Step ตั้งแต่เริ่มรัน (รวม pending/running/skipped) และ
// depends_on ของแต่ละ Step ต่างจาก Run สายตรงที่ไม่มีสองอย่างนี้ — จึงใช้ "มี status" เป็นตัวบอกว่าเป็นแบบ DAG

export function isDagRun(steps: StepResult[]): boolean {
  return steps.length > 0 && steps.some((s) => s.status !== undefined);
}

export interface DagNodeData {
  stepIndex: number;
  botName: string;
  status: NonNullable<StepResult["status"]>;
  deps: number[];
  summary?: string;
  error?: string;
  skippedBecause?: number;
}

// buildDagNodes แปลงผลลัพธ์เป็นข้อมูล node เรียงตาม step_index (query จาก Temporal ไม่รับประกันลำดับ)
export function buildDagNodes(steps: StepResult[]): DagNodeData[] {
  return [...steps]
    .sort((a, b) => a.step_index - b.step_index)
    .map((s) => ({
      stepIndex: s.step_index,
      botName: s.bot_name,
      status: s.status ?? (s.error ? "failed" : "succeeded"),
      deps: s.depends_on ?? [],
      summary: s.summary,
      error: s.error,
      skippedBecause: s.skipped_because,
    }));
}
