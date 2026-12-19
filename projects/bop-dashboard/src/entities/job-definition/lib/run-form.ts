import type { JobDefinition, RunJobBody } from "../model/types";

// ค่าในฟอร์มสั่งรัน Job หนึ่งครั้ง (สร้างจาก config schema ของ Job) — ทุกค่าเป็น string

export interface RunFormValues {
  config: Record<string, string>;
  timeout: string;
  attempts: string;
}

export function initialRunValues(def: JobDefinition): RunFormValues {
  return {
    config: Object.fromEntries(def.config_schema.map((f) => [f.key, ""])),
    timeout: "",
    attempts: "",
  };
}

function isUrl(text: string): boolean {
  try {
    const u = new URL(text);
    return u.protocol === "http:" || u.protocol === "https:";
  } catch {
    return false;
  }
}

function isPositiveInteger(text: string): boolean {
  return /^\d+$/.test(text) && Number(text) >= 1;
}

// validateRunForm คืนข้อความ error ของช่องแรกที่ผิด หรือ null ถ้าผ่าน (backend ตรวจช่องบังคับซ้ำอีกชั้น)
export function validateRunForm(def: JobDefinition, v: RunFormValues): string | null {
  for (const f of def.config_schema) {
    const value = (v.config[f.key] ?? "").trim();
    if (f.required && value === "") {
      return `ต้องกรอก "${f.label}"`;
    }
    if (f.type === "url" && value !== "" && !isUrl(value)) {
      return `"${f.label}" ต้องเป็น URL ที่ขึ้นต้นด้วย http:// หรือ https://`;
    }
  }
  if (v.timeout.trim() !== "" && !isPositiveInteger(v.timeout.trim())) {
    return "Timeout ต้องเป็นจำนวนเต็มตั้งแต่ 1 (วินาที) หรือเว้นว่าง";
  }
  if (v.attempts.trim() !== "" && !isPositiveInteger(v.attempts.trim())) {
    return "จำนวนครั้งที่ลองต้องเป็นจำนวนเต็มตั้งแต่ 1 หรือเว้นว่าง";
  }
  return null;
}

// toRunBody ตัดช่องว่างและไม่ส่งช่อง config ที่ว่าง กับ timeout/attempts ที่ไม่ได้กรอก (ใช้ค่าเริ่มต้นของ Job)
export function toRunBody(v: RunFormValues): RunJobBody {
  const config: Record<string, string> = {};
  for (const [key, raw] of Object.entries(v.config)) {
    const value = raw.trim();
    if (value !== "") config[key] = value;
  }
  const body: RunJobBody = { config };
  if (v.timeout.trim() !== "") body.timeout_seconds = Number(v.timeout.trim());
  if (v.attempts.trim() !== "") body.max_attempts = Number(v.attempts.trim());
  return body;
}
