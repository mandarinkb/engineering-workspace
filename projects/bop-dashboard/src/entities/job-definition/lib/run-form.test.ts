import { describe, expect, it } from "vitest";

import type { JobDefinition } from "../model/types";
import { initialRunValues, toRunBody, validateRunForm } from "./run-form";

const def: JobDefinition = {
  name: "send-report", description: "", task_queue: "q",
  config_schema: [
    { key: "report_id", label: "Report ID", type: "text", required: true },
    { key: "callback_url", label: "Callback URL", type: "url", required: false },
  ],
  default_timeout_seconds: 300, default_max_attempts: 3,
  created_at: "", updated_at: "",
};

describe("run form", () => {
  it("ค่าเริ่มต้น: ทุกช่องว่าง", () => {
    expect(initialRunValues(def)).toEqual({ config: { report_id: "", callback_url: "" }, timeout: "", attempts: "" });
  });

  it("ช่องบังคับว่างไม่ผ่าน และบอก label ของช่อง", () => {
    expect(validateRunForm(def, initialRunValues(def))).toMatch(/Report ID/);
    expect(validateRunForm(def, { config: { report_id: "  ", callback_url: "" }, timeout: "", attempts: "" })).toMatch(/Report ID/);
  });

  it("ช่อง url ที่กรอกต้องเป็น URL (ช่องไม่บังคับเว้นว่างได้)", () => {
    const base = { config: { report_id: "r1", callback_url: "ไม่ใช่ url" }, timeout: "", attempts: "" };
    expect(validateRunForm(def, base)).toMatch(/Callback URL/);
    expect(validateRunForm(def, { ...base, config: { report_id: "r1", callback_url: "" } })).toBeNull();
    expect(validateRunForm(def, { ...base, config: { report_id: "r1", callback_url: "https://example.com/cb" } })).toBeNull();
  });

  it("timeout และจำนวนครั้งที่ใส่ต้องเป็นจำนวนเต็มบวก", () => {
    const ok = { config: { report_id: "r1", callback_url: "" } };
    expect(validateRunForm(def, { ...ok, timeout: "0", attempts: "" })).toMatch(/timeout/i);
    expect(validateRunForm(def, { ...ok, timeout: "", attempts: "x" })).toMatch(/จำนวนครั้ง/);
    expect(validateRunForm(def, { ...ok, timeout: "30", attempts: "2" })).toBeNull();
  });

  it("body: ไม่ส่งช่องที่ว่าง ตัดช่องว่าง และไม่ส่ง timeout/attempts ที่ไม่ได้กรอก", () => {
    expect(toRunBody({ config: { report_id: " r1 ", callback_url: "" }, timeout: "", attempts: "" })).toEqual({ config: { report_id: "r1" } });
    expect(toRunBody({ config: { report_id: "r1", callback_url: "https://x.y" }, timeout: "30", attempts: "2" })).toEqual({
      config: { report_id: "r1", callback_url: "https://x.y" }, timeout_seconds: 30, max_attempts: 2,
    });
  });
});
