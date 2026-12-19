import { describe, expect, it } from "vitest";

import type { Bot } from "@/entities/bot";
import type { ScheduleStep } from "@/entities/schedule";

import {
  appendStep,
  disableDependencies,
  dispatchModeOf,
  enableDependencies,
  removeStepAt,
  toggleDependency,
  validateSteps,
} from "./steps";

const BOTS: Bot[] = [
  { name: "http-status-checker", config_schema: [{ key: "url", label: "URL", type: "url", required: true }] },
];

describe("validateSteps", () => {
  it("ต้องมีอย่างน้อย 1 step", () => {
    expect(validateSteps([], BOTS)).toBe("ต้องมีอย่างน้อย 1 step");
  });

  it("ทุก step ต้องเลือก bot", () => {
    expect(validateSteps([{ bot_name: "", config: {} }], BOTS)).toBe("ทุก step ต้องเลือก bot");
  });

  it("ต้องกรอก config field ที่ required", () => {
    expect(validateSteps([{ bot_name: "http-status-checker", config: {} }], BOTS)).toBe(
      'step ที่ใช้ bot "http-status-checker" ต้องกรอก "URL"',
    );
  });

  it("Kubernetes Job ต้องมี image", () => {
    const step = { bot_name: "http-status-checker", config: { url: "https://example.com" }, k8s_job: { image: " " } };
    expect(validateSteps([step], BOTS)).toContain('ต้องกรอก "image"');
  });

  it("จำนวนครั้งที่ลองสูงสุดต้องเป็นจำนวนเต็มตั้งแต่ 1", () => {
    for (const max_attempts of [0, -1, 1.5]) {
      const step = { bot_name: "http-status-checker", config: { url: "https://example.com" }, max_attempts };
      expect(validateSteps([step], BOTS)).toBe(
        'step ที่ใช้ bot "http-status-checker" ต้องตั้ง "จำนวนครั้งที่ลองสูงสุด" เป็นจำนวนเต็มตั้งแต่ 1 ขึ้นไป',
      );
    }
  });

  it("จำนวนครั้งที่ลองสูงสุดที่ถูกต้องหรือเว้นว่างผ่าน", () => {
    const base = { bot_name: "http-status-checker", config: { url: "https://example.com" } };
    expect(validateSteps([{ ...base, max_attempts: 5 }], BOTS)).toBeNull();
    expect(validateSteps([{ ...base, max_attempts: undefined }], BOTS)).toBeNull();
  });

  it("ผ่านเมื่อครบ", () => {
    expect(validateSteps([{ bot_name: "http-status-checker", config: { url: "https://example.com" } }], BOTS)).toBeNull();
  });
});

describe("dispatchModeOf", () => {
  it("แยกโหมดจาก field ที่มีใน step", () => {
    expect(dispatchModeOf({ bot_name: "b", config: {} })).toBe("local");
    expect(dispatchModeOf({ bot_name: "b", config: {}, task_queue: "q" })).toBe("remote_task_queue");
    expect(dispatchModeOf({ bot_name: "b", config: {}, k8s_job: { image: "i" } })).toBe("k8s_job");
  });
});

describe("dependency helpers", () => {
  const s = (bot: string, depends_on?: number[]): ScheduleStep => ({ bot_name: bot, config: {}, depends_on });
  const deps = (steps: ScheduleStep[]) => steps.map((x) => x.depends_on);

  it("enableDependencies: เริ่มจากสายตรงเดิม (แต่ละ step รอตัวก่อนหน้า) เพื่อให้ผลเท่าเดิมจนกว่าผู้ใช้จะแก้", () => {
    expect(deps(enableDependencies([s("a"), s("b"), s("c")]))).toEqual([[], [0], [1]]);
  });

  it("disableDependencies: ลบ depends_on ออกทุก step", () => {
    expect(deps(disableDependencies([s("a", []), s("b", [0])]))).toEqual([undefined, undefined]);
  });

  it("toggleDependency: เพิ่ม/ลบ index และเรียงจากน้อยไปมาก", () => {
    let steps = [s("a", []), s("b", [0]), s("c", [0])];
    steps = toggleDependency(steps, 2, 1);
    expect(steps[2].depends_on).toEqual([0, 1]);
    steps = toggleDependency(steps, 2, 0);
    expect(steps[2].depends_on).toEqual([1]);
    expect(steps[0].depends_on).toEqual([]);
  });

  it("appendStep: ตอนเปิดโหมดชัดเจน step ใหม่รอ step สุดท้าย ไม่งั้นไม่แนบ depends_on", () => {
    const empty: ScheduleStep = { bot_name: "", config: {} };
    expect(appendStep([s("a", []), s("b", [0])], empty, true)[2].depends_on).toEqual([1]);
    expect(appendStep([s("a"), s("b")], empty, false)[2].depends_on).toBeUndefined();
  });

  it("appendStep: เปิดโหมดชัดเจนตอนมี step เดียว (ยังไม่มี depends_on ให้เห็น) step ที่เพิ่มก็ต้องรอ step ก่อนหน้า", () => {
    // regression: เดิมดูแค่ว่ามี depends_on หรือยัง จึงได้ step ใหม่ที่ไม่รอใครทั้งที่หน้าจอเปิดโหมดชัดเจนอยู่
    const empty: ScheduleStep = { bot_name: "", config: {} };
    const afterEnable = enableDependencies([s("a")]);
    const added = appendStep(afterEnable, empty, true);
    expect(added[1].depends_on).toEqual([0]);
    expect(appendStep(added, empty, true)[2].depends_on).toEqual([1]);
  });

  it("removeStepAt: ลบแล้วเลื่อน index และต่อสายข้ามตัวที่ลบ (ผังผ่านตัวกลางไม่ขาด)", () => {
    // 0 -> 1 -> 2 -> 3 ลบ step 1: step 2 ต้องรอ step 0 แทน, step 3 รอ step 2 (ซึ่งกลายเป็น index 1)
    const steps = [s("a", []), s("b", [0]), s("c", [1]), s("d", [2])];
    expect(deps(removeStepAt(steps, 1))).toEqual([[], [0], [1]]);
  });

  it("removeStepAt: ลบ step ที่มีหลายสาย ให้ step ที่รออยู่รับ dependency ของมันแทนโดยไม่ซ้ำ", () => {
    const steps = [s("a", []), s("b", [0]), s("c", [0]), s("d", [1, 2])];
    // ลบ b (index 1): d เคยรอ b กับ c -> รอ a (dependency ของ b) กับ c
    expect(deps(removeStepAt(steps, 1))).toEqual([[], [0], [0, 1]]);
  });

  it("removeStepAt: โหมดเดิมไม่ถูกเติม depends_on ขึ้นมา", () => {
    expect(deps(removeStepAt([s("a"), s("b"), s("c")], 1))).toEqual([undefined, undefined]);
  });
});
