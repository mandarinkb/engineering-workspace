import type { JobDefinition } from "../model/types";

export type WorkerStatus = "online" | "offline" | "unknown";

// workerStatus แปลง workers_online เป็นสถานะที่แสดง: > 0 online, 0 offline, null/ไม่มีค่า unknown (ถามไม่ได้ ไม่ใช่ offline)
export function workerStatus(def: JobDefinition): WorkerStatus {
  if (def.workers_online === null || def.workers_online === undefined) return "unknown";
  return def.workers_online > 0 ? "online" : "offline";
}
