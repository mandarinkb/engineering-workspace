import { describe, expect, it } from "vitest";

import type { Bot } from "@/entities/bot";
import type { JobDefinition } from "@/entities/job-definition";

import { mergeBotsAndJobs, stepsForSubmit } from "./job-options";

const bots: Bot[] = [{ name: "http-status-checker", config_schema: [{ key: "url", label: "URL", type: "url", required: true }] }];
const def = (name: string, workers: number | null | undefined): JobDefinition => ({
  name, description: "", task_queue: `q-${name}`,
  config_schema: [{ key: "report_id", label: "Report ID", type: "text", required: true }],
  created_at: "", updated_at: "", workers_online: workers,
});

describe("mergeBotsAndJobs", () => {
  it("แยกกลุ่ม Bot ที่ฝังอยู่ กับ Job ในทะเบียน และรวมเป็นรายการเดียวสำหรับค้น config schema", () => {
    const merged = mergeBotsAndJobs(bots, [def("send-report", 1)]);
    expect(merged.builtIn.map((b) => b.name)).toEqual(["http-status-checker"]);
    expect(merged.registry.map((b) => b.name)).toEqual(["send-report"]);
    expect(merged.all.map((b) => b.name)).toEqual(["http-status-checker", "send-report"]);
    expect(merged.all[1].config_schema[0].key).toBe("report_id");
    expect(merged.isRegistryJob("send-report")).toBe(true);
    expect(merged.isRegistryJob("http-status-checker")).toBe(false);
    expect(merged.isRegistryJob("nope")).toBe(false);
  });

  it("ยังใช้ได้เมื่อโหลดไม่ครบ (undefined)", () => {
    const merged = mergeBotsAndJobs(undefined, undefined);
    expect(merged.all).toEqual([]);
    expect(merged.isRegistryJob("x")).toBe(false);
  });

  it("เก็บ definition ของ Job ไว้ให้ค้นด้วยชื่อ", () => {
    const merged = mergeBotsAndJobs(bots, [def("send-report", 0)]);
    expect(merged.definition("send-report")?.task_queue).toBe("q-send-report");
    expect(merged.definition("http-status-checker")).toBeUndefined();
  });
});

describe("stepsForSubmit", () => {
  const isRegistry = (name: string) => name === "send-report";

  it("ตัด task_queue ของ Step ที่เป็น Job ในทะเบียนออก เพื่อให้ backend แปลงคิวตามทะเบียนล่าสุดตอนบันทึก", () => {
    const out = stepsForSubmit(
      [
        { bot_name: "send-report", config: { report_id: "r" }, task_queue: "old-queue", max_attempts: 2 },
        { bot_name: "remote-ping", config: {}, task_queue: "external-job-queue" },
        { bot_name: "http-status-checker", config: { url: "https://x.y" } },
      ],
      isRegistry,
    );
    expect(out[0].task_queue).toBeUndefined();
    expect(out[0].max_attempts).toBe(2);
    expect(out[1].task_queue).toBe("external-job-queue");
    expect(out[2]).toEqual({ bot_name: "http-status-checker", config: { url: "https://x.y" } });
  });

  it("ไม่แก้ array เดิม", () => {
    const steps = [{ bot_name: "send-report", config: {}, task_queue: "q" }];
    stepsForSubmit(steps, isRegistry);
    expect(steps[0].task_queue).toBe("q");
  });
});
