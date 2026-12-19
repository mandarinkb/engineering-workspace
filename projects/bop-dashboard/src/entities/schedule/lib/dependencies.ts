import type { ScheduleStep } from "../model/types";

// resolveDependencies คืน index ของ Step ที่แต่ละ Step ต้องรอ ตามกฎเดียวกับ backend
// (workflow.ResolveDependencies ใน Go): ไม่มี Step ใดระบุ depends_on เลย = โหมดเดิม (Step i รอ Step i-1)
// มิฉะนั้นใช้ depends_on ตามที่ระบุเท่านั้น (Step ที่ไม่ระบุคือ root)
export function resolveDependencies(steps: ScheduleStep[]): number[][] {
  const explicit = hasExplicitDependencies(steps);
  return steps.map((step, i) => {
    if (explicit) return [...(step.depends_on ?? [])];
    return i > 0 ? [i - 1] : [];
  });
}

export function hasExplicitDependencies(steps: ScheduleStep[]): boolean {
  return steps.some((s) => (s.depends_on?.length ?? 0) > 0);
}
