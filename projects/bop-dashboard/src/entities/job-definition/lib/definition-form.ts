import type { JobConfigField, JobConfigFieldType, JobDefinition, PutJobDefinitionBody } from "../model/types";

// ตรวจและแปลงค่าในฟอร์มเพิ่ม/แก้ Job ในทะเบียน — กฎตรงกับ backend (internal/domain/jobdef) เพื่อให้ผู้ใช้เห็นข้อผิดพลาด
// ทันที แต่ backend ยังตรวจซ้ำเสมอ (ที่นี่ไม่ใช่ที่ป้องกันจริง)

export interface FieldRow {
  key: string;
  label: string;
  type: JobConfigFieldType;
  required: boolean;
}

// ค่าในฟอร์มเป็น string ทั้งหมด (ช่องตัวเลขเว้นว่างได้ = ไม่ตั้งค่าเริ่มต้น)
export interface DefinitionFormValues {
  name: string;
  description: string;
  taskQueue: string;
  fields: FieldRow[];
  defaultTimeout: string;
  defaultAttempts: string;
}

export const EMPTY_FORM: DefinitionFormValues = {
  name: "",
  description: "",
  taskQueue: "",
  fields: [],
  defaultTimeout: "",
  defaultAttempts: "",
};

// คิวของ worker ใน BOP เอง ต้องเท่ากับ jobdef.ReservedTaskQueue ฝั่ง backend
const RESERVED_QUEUE = "bop-workflows";
const NAME_RE = /^[a-z0-9][a-z0-9-]{1,62}$/;
const QUEUE_RE = /^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$/;
const KEY_RE = /^[a-z][a-z0-9_]{0,63}$/;
const MAX_FIELDS = 50;
const MAX_DESCRIPTION = 500;
const MAX_LABEL = 100;

function isPositiveInteger(text: string): boolean {
  return /^\d+$/.test(text) && Number(text) >= 1;
}

// validateDefinitionForm คืนข้อความ error ของช่องแรกที่ผิด หรือ null ถ้าผ่าน — editing=true ข้ามการตรวจชื่อ (แก้ชื่อไม่ได้)
export function validateDefinitionForm(v: DefinitionFormValues, opts: { editing: boolean }): string | null {
  if (!opts.editing && !NAME_RE.test(v.name.trim())) {
    return "ชื่อต้องเป็นตัวพิมพ์เล็ก ตัวเลข และขีด ยาว 2-63 ตัว และขึ้นต้นด้วยตัวอักษรหรือตัวเลข";
  }
  if ([...v.description].length > MAX_DESCRIPTION) {
    return `คำอธิบายต้องไม่เกิน ${MAX_DESCRIPTION} ตัวอักษร`;
  }
  const queue = v.taskQueue.trim();
  if (!QUEUE_RE.test(queue)) {
    return "Task queue ต้องเป็นตัวอักษร ตัวเลข จุด ขีด หรือขีดล่าง ไม่เกิน 128 ตัว และขึ้นต้นด้วยตัวอักษรหรือตัวเลข";
  }
  if (queue === RESERVED_QUEUE) {
    return `Task queue "${RESERVED_QUEUE}" เป็นของ BOP เอง ใช้ไม่ได้`;
  }
  if (v.fields.length > MAX_FIELDS) {
    return `ช่อง config ต้องไม่เกิน ${MAX_FIELDS} ช่อง`;
  }
  const seen = new Set<string>();
  for (const [i, f] of v.fields.entries()) {
    const n = i + 1;
    if (!KEY_RE.test(f.key)) {
      return `ช่อง config ที่ ${n}: key ต้องขึ้นต้นด้วยตัวพิมพ์เล็ก และมีแค่ตัวพิมพ์เล็ก ตัวเลข ขีดล่าง (ไม่เกิน 64 ตัว)`;
    }
    if (seen.has(f.key)) {
      return `ช่อง config ที่ ${n}: key "${f.key}" ซ้ำ`;
    }
    seen.add(f.key);
    if (f.label.trim() === "" || [...f.label].length > MAX_LABEL) {
      return `ช่อง config ที่ ${n}: ต้องกรอกชื่อที่แสดง (ไม่เกิน ${MAX_LABEL} ตัวอักษร)`;
    }
  }
  if (v.defaultTimeout.trim() !== "" && !isPositiveInteger(v.defaultTimeout.trim())) {
    return "Timeout เริ่มต้นต้องเป็นจำนวนเต็มตั้งแต่ 1 (วินาที) หรือเว้นว่าง";
  }
  if (v.defaultAttempts.trim() !== "" && !isPositiveInteger(v.defaultAttempts.trim())) {
    return "จำนวนครั้งที่ลองเริ่มต้นต้องเป็นจำนวนเต็มตั้งแต่ 1 หรือเว้นว่าง";
  }
  return null;
}

// toPutBody แปลงฟอร์ม (ที่ผ่าน validate แล้ว) เป็น body ของ PUT — field ตัวเลขที่เว้นว่างไม่ถูกส่ง
export function toPutBody(v: DefinitionFormValues): PutJobDefinitionBody {
  const body: PutJobDefinitionBody = {
    description: v.description,
    task_queue: v.taskQueue.trim(),
    config_schema: v.fields.map((f): JobConfigField => ({ key: f.key, label: f.label, type: f.type, required: f.required })),
  };
  if (v.defaultTimeout.trim() !== "") body.default_timeout_seconds = Number(v.defaultTimeout.trim());
  if (v.defaultAttempts.trim() !== "") body.default_max_attempts = Number(v.defaultAttempts.trim());
  return body;
}

// fromDefinition เติมฟอร์มแก้ไขจากข้อมูลที่ backend ส่งมา
export function fromDefinition(d: JobDefinition): DefinitionFormValues {
  return {
    name: d.name,
    description: d.description,
    taskQueue: d.task_queue,
    fields: d.config_schema.map((f) => ({ key: f.key, label: f.label, type: f.type, required: f.required })),
    defaultTimeout: d.default_timeout_seconds === undefined ? "" : String(d.default_timeout_seconds),
    defaultAttempts: d.default_max_attempts === undefined ? "" : String(d.default_max_attempts),
  };
}
