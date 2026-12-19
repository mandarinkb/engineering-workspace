"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import {
  EMPTY_FORM,
  fromDefinition,
  toPutBody,
  validateDefinitionForm,
  type DefinitionFormValues,
  type FieldRow,
  type JobDefinition,
} from "@/entities/job-definition";
import { useSaveJobDefinition } from "../api/use-job-definition-mutations";

const EMPTY_FIELD: FieldRow = { key: "", label: "", type: "text", required: false };

// JobDefinitionForm เพิ่ม (ไม่ส่ง initial) หรือแก้ (ส่ง initial) Job ในทะเบียน — ชื่อตั้งได้ตอนสร้างเท่านั้น
// (เป็นกุญแจของรายการและเป็น bot_name ที่ Step อ้างถึง) บันทึกด้วย PUT แทนที่ทั้งก้อน
export function JobDefinitionForm({ initial }: { initial?: JobDefinition }) {
  const router = useRouter();
  const save = useSaveJobDefinition();
  const editing = initial !== undefined;
  const [values, setValues] = useState<DefinitionFormValues>(initial ? fromDefinition(initial) : EMPTY_FORM);
  const [error, setError] = useState<string | null>(null);

  function set<K extends keyof DefinitionFormValues>(key: K, value: DefinitionFormValues[K]) {
    setValues((v) => ({ ...v, [key]: value }));
  }
  function setField(index: number, patch: Partial<FieldRow>) {
    set("fields", values.fields.map((f, i) => (i === index ? { ...f, ...patch } : f)));
  }

  function submit(event: React.FormEvent) {
    event.preventDefault();
    const problem = validateDefinitionForm(values, { editing });
    setError(problem);
    if (problem) return;
    save.mutate(
      { name: values.name.trim(), body: toPutBody(values) },
      { onSuccess: () => router.push("/registry"), onError: (err) => setError(err.message) },
    );
  }

  return (
    <form onSubmit={submit} className="flex max-w-2xl flex-col gap-5">
      <label className="flex flex-col gap-1">
        <span className="text-sm font-medium">ชื่อ Job</span>
        <input
          value={values.name}
          onChange={(e) => set("name", e.target.value)}
          disabled={editing}
          placeholder="send-report"
          className="field px-3 py-2 font-mono disabled:bg-gray-100 dark:disabled:bg-gray-800"
        />
        <span className="text-xs text-gray-500">
          ตัวพิมพ์เล็ก ตัวเลข และขีด เป็นค่า bot_name ที่ Step ใช้อ้างถึง {editing && "(แก้ชื่อไม่ได้ ถ้าจะเปลี่ยนให้ลบแล้วสร้างใหม่)"}
        </span>
      </label>

      <label className="flex flex-col gap-1">
        <span className="text-sm font-medium">คำอธิบาย</span>
        <textarea value={values.description} onChange={(e) => set("description", e.target.value)} rows={2} className="field px-3 py-2" />
      </label>

      <label className="flex flex-col gap-1">
        <span className="text-sm font-medium">Task queue</span>
        <input
          value={values.taskQueue}
          onChange={(e) => set("taskQueue", e.target.value)}
          placeholder="report-queue"
          className="field px-3 py-2 font-mono"
        />
        <span className="text-xs text-gray-500">
          คิวที่ container ของ Job ดึงงาน ต้องตรงกับ TASK_QUEUE ของ container (ห้ามเป็น bop-workflows)
        </span>
      </label>

      <fieldset className="flex flex-col gap-3 rounded-lg border border-gray-200 p-4 dark:border-gray-700">
        <legend className="px-1 text-sm font-medium">ช่อง config ที่ต้องกรอกตอนสั่งรัน</legend>
        {values.fields.length === 0 && <p className="text-sm text-gray-500">ไม่มีช่อง config (Job นี้สั่งรันได้โดยไม่ต้องกรอกอะไร)</p>}
        {values.fields.map((f, i) => (
          <div key={i} className="flex flex-wrap items-center gap-2">
            <input
              aria-label={`key ของช่อง ${i + 1}`}
              value={f.key}
              onChange={(e) => setField(i, { key: e.target.value })}
              placeholder="key"
              className="field w-40 px-2 py-1.5 font-mono text-sm"
            />
            <input
              aria-label={`ชื่อที่แสดงของช่อง ${i + 1}`}
              value={f.label}
              onChange={(e) => setField(i, { label: e.target.value })}
              placeholder="ชื่อที่แสดง"
              className="field w-48 px-2 py-1.5 text-sm"
            />
            <select
              aria-label={`ชนิดของช่อง ${i + 1}`}
              value={f.type}
              onChange={(e) => setField(i, { type: e.target.value as FieldRow["type"] })}
              className="field px-2 py-1.5 text-sm"
            >
              <option value="text">text</option>
              <option value="url">url</option>
            </select>
            <label className="flex items-center gap-1 text-sm">
              <input type="checkbox" checked={f.required} onChange={(e) => setField(i, { required: e.target.checked })} />
              บังคับ
            </label>
            <button
              type="button"
              onClick={() => set("fields", values.fields.filter((_, j) => j !== i))}
              className="text-xs text-red-600 hover:underline"
            >
              ลบ
            </button>
          </div>
        ))}
        <button type="button" onClick={() => set("fields", [...values.fields, { ...EMPTY_FIELD }])} className="btn-secondary self-start px-3 py-1 text-sm">
          + เพิ่มช่อง
        </button>
        <p className="text-xs text-amber-700 dark:text-amber-400">
          ค่าใน config ถูกเก็บใน Temporal history แบบอ่านได้ ห้ามใส่ความลับ (รหัสผ่าน, token) ให้ Job อ่านความลับจาก environment ของ container ตัวเอง
        </p>
      </fieldset>

      <div className="flex flex-wrap gap-4">
        <label className="flex flex-col gap-1">
          <span className="text-sm font-medium">Timeout เริ่มต้น (วินาที)</span>
          <input
            value={values.defaultTimeout}
            onChange={(e) => set("defaultTimeout", e.target.value)}
            inputMode="numeric"
            placeholder="ค่ากลางของระบบ (30)"
            className="field w-48 px-3 py-2"
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="text-sm font-medium">จำนวนครั้งที่ลองเริ่มต้น</span>
          <input
            value={values.defaultAttempts}
            onChange={(e) => set("defaultAttempts", e.target.value)}
            inputMode="numeric"
            placeholder="ค่ากลางของระบบ (3)"
            className="field w-48 px-3 py-2"
          />
        </label>
      </div>

      {error && (
        <p role="alert" className="rounded-md border border-red-300 bg-red-50 px-3 py-2 text-sm text-red-700 dark:border-red-800 dark:bg-red-950 dark:text-red-300">
          {error}
        </p>
      )}

      <div className="flex gap-3">
        <button type="submit" disabled={save.isPending} className="btn-primary px-4 py-2 disabled:opacity-50">
          {save.isPending ? "กำลังบันทึก..." : editing ? "บันทึกการแก้ไข" : "เพิ่ม Job"}
        </button>
        <button type="button" onClick={() => router.push("/registry")} className="btn-secondary px-4 py-2">
          ยกเลิก
        </button>
      </div>
      {editing && (
        <p className="text-xs text-gray-500">
          การแก้ทะเบียนไม่เปลี่ยน Schedule ที่สร้างไปแล้ว (Schedule เก็บคิวและค่าเริ่มต้นไว้ตอนสร้าง) ต้องบันทึก Schedule นั้นใหม่ถึงจะใช้ค่าใหม่
        </p>
      )}
    </form>
  );
}
