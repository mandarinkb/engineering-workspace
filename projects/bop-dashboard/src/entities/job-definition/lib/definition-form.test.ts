import { describe, expect, it } from "vitest";

import type { JobDefinition } from "../model/types";
import { EMPTY_FORM, fromDefinition, toPutBody, validateDefinitionForm, type DefinitionFormValues } from "./definition-form";

const valid = (): DefinitionFormValues => ({
  name: "send-report",
  description: "ส่งรายงาน",
  taskQueue: "report-queue",
  fields: [{ key: "report_id", label: "Report ID", type: "text", required: true }],
  defaultTimeout: "300",
  defaultAttempts: "",
});

describe("validateDefinitionForm", () => {
  it("ข้อมูลถูกต้องผ่าน", () => {
    expect(validateDefinitionForm(valid(), { editing: false })).toBeNull();
  });

  it("ฟอร์มเปล่าไม่ผ่านและบอกช่องแรกที่ผิด", () => {
    expect(validateDefinitionForm(EMPTY_FORM, { editing: false })).toMatch(/ชื่อ/);
  });

  it.each([
    ["ชื่อมีตัวพิมพ์ใหญ่", { name: "SendReport" }, /ชื่อ/],
    ["ชื่อขึ้นต้นด้วยขีด", { name: "-abc" }, /ชื่อ/],
    ["ชื่อสั้นเกินไป", { name: "a" }, /ชื่อ/],
    ["คิวว่าง", { taskQueue: "" }, /task queue/i],
    ["คิวมีช่องว่าง", { taskQueue: "my queue" }, /task queue/i],
    ["คิวที่สงวนไว้ของ BOP", { taskQueue: "bop-workflows" }, /bop-workflows/],
    ["คำอธิบายยาวเกิน 500", { description: "ก".repeat(501) }, /คำอธิบาย/],
    ["timeout ไม่ใช่จำนวนเต็มบวก", { defaultTimeout: "0" }, /timeout/i],
    ["timeout เป็นทศนิยม", { defaultTimeout: "1.5" }, /timeout/i],
    ["attempts ติดลบ", { defaultAttempts: "-1" }, /จำนวนครั้ง/],
  ])("%s ไม่ผ่าน", (_name, patch, message) => {
    expect(validateDefinitionForm({ ...valid(), ...patch }, { editing: false })).toMatch(message);
  });

  it("ตอนแก้ไขไม่ตรวจชื่อ (ชื่อเปลี่ยนไม่ได้)", () => {
    expect(validateDefinitionForm({ ...valid(), name: "" }, { editing: true })).toBeNull();
  });

  it("ตรวจช่อง config: key, label, ชนิด และ key ซ้ำ", () => {
    const base = valid();
    expect(validateDefinitionForm({ ...base, fields: [{ key: "Bad Key", label: "x", type: "text", required: false }] }, { editing: false })).toMatch(/key/);
    expect(validateDefinitionForm({ ...base, fields: [{ key: "a", label: "  ", type: "text", required: false }] }, { editing: false })).toMatch(/ชื่อที่แสดง/);
    expect(
      validateDefinitionForm(
        { ...base, fields: [{ key: "a", label: "A", type: "text", required: false }, { key: "a", label: "B", type: "url", required: false }] },
        { editing: false },
      ),
    ).toMatch(/ซ้ำ/);
  });

  it("ช่อง config เกิน 50 ไม่ผ่าน", () => {
    const fields = Array.from({ length: 51 }, (_, i) => ({ key: `k${i}`, label: "L", type: "text" as const, required: false }));
    expect(validateDefinitionForm({ ...valid(), fields }, { editing: false })).toMatch(/50/);
  });
});

describe("toPutBody / fromDefinition", () => {
  it("แปลงฟอร์มเป็น body: ตัดช่องว่าง แปลงตัวเลข และไม่ส่ง default ที่เว้นว่าง", () => {
    const body = toPutBody({ ...valid(), taskQueue: " report-queue ", defaultTimeout: " 300 ", defaultAttempts: "" });
    expect(body).toEqual({
      description: "ส่งรายงาน",
      task_queue: "report-queue",
      config_schema: [{ key: "report_id", label: "Report ID", type: "text", required: true }],
      default_timeout_seconds: 300,
    });
    expect("default_max_attempts" in body).toBe(false);
  });

  it("แปลงกลับจาก JobDefinition เป็นค่าในฟอร์ม และ round-trip ได้", () => {
    const def: JobDefinition = {
      name: "send-report", description: "d", task_queue: "q",
      config_schema: [{ key: "a", label: "A", type: "url", required: true }],
      default_timeout_seconds: 60, default_max_attempts: 4,
      created_at: "2026-12-19T00:00:00Z", updated_at: "2026-12-19T00:00:00Z", workers_online: 1,
    };
    const form = fromDefinition(def);
    expect(form).toEqual({
      name: "send-report", description: "d", taskQueue: "q",
      fields: [{ key: "a", label: "A", type: "url", required: true }],
      defaultTimeout: "60", defaultAttempts: "4",
    });
    expect(toPutBody(form)).toEqual({
      description: "d", task_queue: "q", config_schema: def.config_schema, default_timeout_seconds: 60, default_max_attempts: 4,
    });
  });
});
