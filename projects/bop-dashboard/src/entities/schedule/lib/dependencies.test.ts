import { describe, expect, it } from "vitest";

import type { ScheduleStep } from "../model/types";
import { hasExplicitDependencies, resolveDependencies } from "./dependencies";

const step = (depends_on?: number[]): ScheduleStep => ({ bot_name: "b", config: {}, depends_on });

describe("resolveDependencies", () => {
  it("ไม่มี depends_on เลย = โหมดเดิม แต่ละ step รอ step ก่อนหน้า", () => {
    expect(resolveDependencies([step(), step(), step()])).toEqual([[], [0], [1]]);
  });

  it("โหมดชัดเจน: ใช้ตามที่ระบุ และ step ที่ไม่ระบุคือ root", () => {
    expect(resolveDependencies([step(), step([0]), step([0]), step([1]), step([2])])).toEqual([[], [0], [0], [1], [2]]);
    expect(resolveDependencies([step(), step([0]), step()])).toEqual([[], [0], []]);
  });

  it("ไม่แก้ค่าของ step เดิม", () => {
    const steps = [step(), step([0])];
    resolveDependencies(steps)[1].push(9);
    expect(steps[1].depends_on).toEqual([0]);
  });

  it("ไม่มี step", () => {
    expect(resolveDependencies([])).toEqual([]);
  });
});

describe("hasExplicitDependencies", () => {
  it("depends_on ว่างหรือไม่มี = ไม่ชัดเจน", () => {
    expect(hasExplicitDependencies([step(), step([])])).toBe(false);
    expect(hasExplicitDependencies([step(), step([0])])).toBe(true);
  });
});
