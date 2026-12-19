import type { DispatchMode, ScheduleStep } from "@/entities/schedule";

// max_attempts ว่าง = ใช้ค่าเริ่มต้นของ backend (3) — ตรงกับที่ UI-GUIDE.md ระบุไว้ที่ฟอร์ม Steps
export const DEFAULT_MAX_ATTEMPTS = 3;

export interface GraphNodeData {
  index: number;
  botName: string;
  mode: DispatchMode;
  modeLabel: string;
  // ปลายทางของโหมด: task queue ของ remote หรือ image ของ k8s (local ไม่มี)
  target?: string;
  maxAttempts: number;
  // config ที่ตั้งไว้ในรูป "key=value" ตัดค่ายาวไม่ให้ดันกรอบ node
  configPairs: string[];
}

const MODE_LABELS: Record<DispatchMode, string> = {
  local: "Local Bot",
  remote_task_queue: "Remote Task Queue",
  k8s_job: "Kubernetes Job",
};

const MAX_VALUE_LENGTH = 32;

// dispatchModeOf ตัดสินโหมดจาก field ที่ backend ส่งมา: k8s_job และ task_queue เป็น
// mutually exclusive ตามที่ฟอร์ม Steps บังคับไว้ ไม่มีทั้งคู่ = รันใน worker ของ BOP (local)
export function dispatchModeOf(step: ScheduleStep): DispatchMode {
  if (step.k8s_job) return "k8s_job";
  if (step.task_queue) return "remote_task_queue";
  return "local";
}

function truncate(value: string): string {
  return value.length > MAX_VALUE_LENGTH ? `${value.slice(0, MAX_VALUE_LENGTH - 1)}…` : value;
}

// buildGraphNodes แปลง steps ของ schedule เป็นข้อมูลของ node ในผัง — ข้อมูลปัจจุบันของ
// BOP เป็นสายตรงเสมอ (step ถัดไปเริ่มเมื่อก่อนหน้าสำเร็จ ดู entities/workflow-run/lib/pipeline.ts)
// จึงไม่มี edge แตกแขนง ลำดับใน array คือลำดับการรัน
export function buildGraphNodes(steps: ScheduleStep[] | undefined): GraphNodeData[] {
  return (steps ?? []).map((step, index) => {
    const mode = dispatchModeOf(step);
    return {
      index,
      botName: step.bot_name,
      mode,
      modeLabel: MODE_LABELS[mode],
      target: mode === "k8s_job" ? step.k8s_job?.image : mode === "remote_task_queue" ? step.task_queue : undefined,
      maxAttempts: step.max_attempts ?? DEFAULT_MAX_ATTEMPTS,
      configPairs: Object.entries(step.config ?? {}).map(([k, v]) => `${k}=${truncate(String(v))}`),
    };
  });
}
