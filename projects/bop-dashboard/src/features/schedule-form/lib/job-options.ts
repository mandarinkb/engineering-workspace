import type { Bot } from "@/entities/bot";
import type { JobDefinition } from "@/entities/job-definition";
import type { ScheduleStep } from "@/entities/schedule";

export interface MergedJobs {
  // Bot ที่ฝังอยู่ใน BOP (GET /bots)
  builtIn: Bot[];
  // Job ในทะเบียน แปลงให้มีรูปเดียวกับ Bot (ชื่อ + config schema) เพื่อใช้ฟอร์ม config ชุดเดียวกัน
  registry: Bot[];
  // ทั้งสองรวมกัน ใช้ค้น config schema ของ step ด้วยชื่อ
  all: Bot[];
  isRegistryJob: (name: string) => boolean;
  definition: (name: string) => JobDefinition | undefined;
}

// mergeBotsAndJobs รวมรายการให้ฟอร์ม Steps เลือกได้ทั้งสองแบบ — รับ undefined ได้ (ยังโหลดไม่เสร็จ) อยู่ชั้น feature
// เพราะต้องรู้จักทั้ง entity bot และ entity job-definition (slice ชั้น entities import กันเองไม่ได้)
export function mergeBotsAndJobs(bots: Bot[] | undefined, defs: JobDefinition[] | undefined): MergedJobs {
  const builtIn = bots ?? [];
  const jobs = defs ?? [];
  const registry: Bot[] = jobs.map((d) => ({ name: d.name, config_schema: d.config_schema }));
  const byName = new Map(jobs.map((d) => [d.name, d]));
  return {
    builtIn,
    registry,
    all: [...builtIn, ...registry],
    isRegistryJob: (name) => byName.has(name),
    definition: (name) => byName.get(name),
  };
}

// stepsForSubmit เตรียม steps ก่อนส่ง backend: Step ที่เป็น Job ในทะเบียนถูกตัด task_queue ออก เพื่อให้ backend แปลงคิวตาม
// ทะเบียนล่าสุดตอนบันทึก (Schedule เก็บคิวที่แปลงแล้วไว้ จึงมี task_queue ติดมาตอนเปิดแก้ — ถ้าส่งกลับไปทั้งอย่างนั้นการ
// เปลี่ยนคิวในทะเบียนจะไม่มีผลกับ Schedule นี้) Step ที่ระบุคิว/Kubernetes เอง และ Bot ที่ฝังอยู่ ไม่ถูกแตะ
export function stepsForSubmit(steps: ScheduleStep[], isRegistryJob: (name: string) => boolean): ScheduleStep[] {
  return steps.map((step) => {
    if (!isRegistryJob(step.bot_name) || step.task_queue === undefined) return step;
    const { task_queue: _dropped, ...rest } = step;
    void _dropped;
    return rest;
  });
}
