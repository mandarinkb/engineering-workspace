import type { Bot, ConfigField } from "@/entities/bot";
import { hasExplicitDependencies, type DispatchMode, type ScheduleStep } from "@/entities/schedule";

// dispatchModeOf derive DispatchMode จาก field ที่มีอยู่จริงใน step (ดู workflow.Step
// ฝั่ง Go: TaskQueue/K8sJob เป็น optional field ที่ mutually exclusive กันโดยธรรมชาติ —
// ไม่ได้เก็บเป็น field แยกตรงๆ ใน ScheduleStep เพราะ backend ไม่รู้จัก concept
// "dispatch mode" เลย รู้แค่ว่า step มี task_queue/k8s_job หรือไม่เท่านั้น)
export function dispatchModeOf(step: ScheduleStep): DispatchMode {
  if (step.k8s_job) return "k8s_job";
  if (step.task_queue) return "remote_task_queue";
  return "local";
}

export function configSchemaFor(bots: Bot[] | undefined, botName: string): ConfigField[] {
  return bots?.find((b) => b.name === botName)?.config_schema ?? [];
}

export const EMPTY_STEP: ScheduleStep = { bot_name: "", config: {} };

// validateSteps เช็ค steps ด้วยมือก่อน submit (ไม่ผ่าน zod เพราะ shape ของ config เปลี่ยน
// ตาม bot ที่เลือกแบบ runtime) — คืนข้อความ error ตัวแรกที่เจอ หรือ null ถ้าผ่าน ใช้ร่วมกัน
// ทั้งฟอร์ม schedule และฟอร์ม run workflow (backend รับ []workflow.Step shape เดียวกัน)
export function validateSteps(steps: ScheduleStep[], bots: Bot[] | undefined): string | null {
  if (steps.length === 0) {
    return "ต้องมีอย่างน้อย 1 step";
  }
  for (const step of steps) {
    if (!step.bot_name) {
      return "ทุก step ต้องเลือก bot";
    }
    for (const field of configSchemaFor(bots, step.bot_name)) {
      if (field.required && !step.config[field.key]) {
        return `step ที่ใช้ bot "${step.bot_name}" ต้องกรอก "${field.label}"`;
      }
    }
    // K8s Job hybrid execution ต้องมี image เสมอ (ตรงกับ validation ฝั่ง backend ใน
    // internal/workflow/k8sjob.go: RunKubernetesJob คืน bot.ConfigError ถ้าไม่มี) —
    // เช็คตรงนี้ก่อน submit เพื่อให้ user เห็น error เร็วกว่ารอ backend ตอบกลับมา
    if (step.k8s_job && !step.k8s_job.image.trim()) {
      return `step ที่ใช้ bot "${step.bot_name}" (Kubernetes Job) ต้องกรอก "image"`;
    }
    // max_attempts ว่างได้ (= ค่าเริ่มต้น 3 ฝั่ง backend) แต่ถ้ากรอกต้องเป็นจำนวนเต็ม ≥ 1 ตรงกับ
    // workflow.ValidateSteps ฝั่ง Go — 0 หรือติดลบ Temporal จะตีความเป็นลองใหม่ไม่จำกัด
    if (step.max_attempts !== undefined && (!Number.isInteger(step.max_attempts) || step.max_attempts < 1)) {
      return `step ที่ใช้ bot "${step.bot_name}" ต้องตั้ง "จำนวนครั้งที่ลองสูงสุด" เป็นจำนวนเต็มตั้งแต่ 1 ขึ้นไป`;
    }
  }
  return null;
}

// ---- Dependency ระหว่าง step (depends_on) ---------------------------------------------------
// กฎเดียวกับ backend: ไม่มี step ใดมี depends_on เลย = รันเรียงตัวต่อตัว (โหมดเดิม ไม่แนบ field) มีอย่างน้อยหนึ่ง
// step = โหมดชัดเจน ทุก step ใช้ depends_on ที่ระบุ (ว่าง = เริ่มทันที) และ depends_on ชี้ได้เฉพาะ step ก่อนหน้า

// enableDependencies สลับเข้าโหมดชัดเจนโดยเริ่มจากสายตรงเดิม (step i รอ step i-1) ให้ผลเท่าเดิมจนกว่าผู้ใช้จะแก้
export function enableDependencies(steps: ScheduleStep[]): ScheduleStep[] {
  return steps.map((s, i) => ({ ...s, depends_on: i === 0 ? [] : [i - 1] }));
}

// disableDependencies กลับสู่โหมดเดิม ลบ depends_on ออกทุก step
export function disableDependencies(steps: ScheduleStep[]): ScheduleStep[] {
  return steps.map((s) => {
    const { depends_on: _dropped, ...rest } = s;
    void _dropped;
    return rest;
  });
}

// toggleDependency ติ๊กเพิ่ม/เอาออกว่า step `index` รอ step `dep` และเก็บเรียงจากน้อยไปมาก
export function toggleDependency(steps: ScheduleStep[], index: number, dep: number): ScheduleStep[] {
  return steps.map((s, i) => {
    if (i !== index) return s;
    const current = s.depends_on ?? [];
    const next = current.includes(dep) ? current.filter((d) => d !== dep) : [...current, dep].sort((a, b) => a - b);
    return { ...s, depends_on: next };
  });
}

// appendStep เพิ่ม step ท้ายสุด: ตอนเปิดโหมดชัดเจน step ใหม่รอ step สุดท้ายเดิม (กรณีทั่วไปคือต่อท้ายสาย)
// ต้องรับ `explicit` จากผู้เรียกเพราะดูจาก steps อย่างเดียวไม่พอ: เปิดโหมดตอนมี step เดียวจะยังไม่มี
// depends_on ให้เห็น (step แรกรอใครไม่ได้) แต่หน้าจอต้องถือว่าเป็นโหมดชัดเจนแล้ว
export function appendStep(steps: ScheduleStep[], empty: ScheduleStep, explicit: boolean): ScheduleStep[] {
  const added: ScheduleStep = explicit && steps.length > 0 ? { ...empty, depends_on: [steps.length - 1] } : { ...empty };
  return [...steps, added];
}

// removeStepAt ลบ step แล้วเลื่อน index ของ depends_on ที่ชี้เลยตำแหน่งนั้นลงหนึ่ง และ step ที่เคยรอตัวที่ลบ
// จะรับ dependency ของตัวที่ลบแทน (ต่อสายข้าม ไม่ให้ผังขาดหรือกลายเป็น root โดยไม่ตั้งใจ)
export function removeStepAt(steps: ScheduleStep[], index: number): ScheduleStep[] {
  const removedDeps = steps[index]?.depends_on ?? [];
  return steps
    .filter((_, i) => i !== index)
    .map((s) => {
      if (s.depends_on === undefined) return s;
      const bridged = s.depends_on.flatMap((d) => (d === index ? removedDeps : [d]));
      const shifted = bridged.map((d) => (d > index ? d - 1 : d));
      return { ...s, depends_on: [...new Set(shifted)].sort((a, b) => a - b) };
    });
}
