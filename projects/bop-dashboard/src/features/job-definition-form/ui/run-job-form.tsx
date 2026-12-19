"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

import { ApiError } from "@/shared/api";
import { initialRunValues, toRunBody, validateRunForm, workerStatus, type JobDefinition } from "@/entities/job-definition";
import { useRunJobDefinition } from "../api/use-job-definition-mutations";

// RunJobForm สร้างฟอร์มสั่งรัน Job หนึ่งครั้งจาก config schema ของมัน แล้วไปหน้ารายละเอียด Run เมื่อสำเร็จ — ถ้า backend
// ปฏิเสธ (409) เพราะไม่มี worker ดึงคิวอยู่ แสดงเหตุผลพร้อมปุ่มรันต่อแบบบังคับ
export function RunJobForm({ definition }: { definition: JobDefinition }) {
  const router = useRouter();
  const run = useRunJobDefinition();
  const [values, setValues] = useState(() => initialRunValues(definition));
  const [error, setError] = useState<string | null>(null);
  const [noWorker, setNoWorker] = useState(false);

  function start(force: boolean) {
    const problem = validateRunForm(definition, values);
    setError(problem);
    setNoWorker(false);
    if (problem) return;
    run.mutate(
      { name: definition.name, body: toRunBody(values), force },
      {
        onSuccess: (res) => router.push(`/workflow-runs/${encodeURIComponent(res.workflow_id)}`),
        onError: (err) => {
          setError(err.message);
          setNoWorker(err instanceof ApiError && err.status === 409);
        },
      },
    );
  }

  const status = workerStatus(definition);
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        start(false);
      }}
      className="flex max-w-xl flex-col gap-4"
    >
      {definition.description && <p className="text-sm text-gray-600 dark:text-gray-400">{definition.description}</p>}
      {status === "offline" && (
        <p className="rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:border-amber-700 dark:bg-amber-950 dark:text-amber-300">
          ตอนนี้ไม่มี worker ดึงคิว <span className="font-mono">{definition.task_queue}</span> อยู่ ถ้าสั่งรัน งานจะรอจนกว่า container ของ Job จะเริ่ม
        </p>
      )}
      {definition.config_schema.map((f) => (
        <label key={f.key} className="flex flex-col gap-1">
          <span className="text-sm font-medium">
            {f.label}
            {f.required && " *"}
          </span>
          <input
            value={values.config[f.key] ?? ""}
            onChange={(e) => setValues((v) => ({ ...v, config: { ...v.config, [f.key]: e.target.value } }))}
            type={f.type === "url" ? "url" : "text"}
            className="field px-3 py-2"
          />
        </label>
      ))}
      <div className="flex flex-wrap gap-4">
        <label className="flex flex-col gap-1">
          <span className="text-sm font-medium">Timeout (วินาที)</span>
          <input
            value={values.timeout}
            onChange={(e) => setValues((v) => ({ ...v, timeout: e.target.value }))}
            inputMode="numeric"
            placeholder={definition.default_timeout_seconds ? `ค่าเริ่มต้นของ Job (${definition.default_timeout_seconds})` : "ค่ากลางของระบบ"}
            className="field w-56 px-3 py-2"
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="text-sm font-medium">จำนวนครั้งที่ลอง</span>
          <input
            value={values.attempts}
            onChange={(e) => setValues((v) => ({ ...v, attempts: e.target.value }))}
            inputMode="numeric"
            placeholder={definition.default_max_attempts ? `ค่าเริ่มต้นของ Job (${definition.default_max_attempts})` : "ค่ากลางของระบบ"}
            className="field w-56 px-3 py-2"
          />
        </label>
      </div>
      <p className="text-xs text-amber-700 dark:text-amber-400">ค่าที่กรอกถูกเก็บใน Temporal history แบบอ่านได้ ห้ามใส่ความลับ</p>

      {error && (
        <p role="alert" className="rounded-md border border-red-300 bg-red-50 px-3 py-2 text-sm text-red-700 dark:border-red-800 dark:bg-red-950 dark:text-red-300">
          {error}
        </p>
      )}
      <div className="flex flex-wrap gap-3">
        <button type="submit" disabled={run.isPending} className="btn-primary px-4 py-2 disabled:opacity-50">
          {run.isPending ? "กำลังสั่งรัน..." : "รัน"}
        </button>
        {noWorker && (
          <button type="button" onClick={() => start(true)} disabled={run.isPending} className="btn-secondary px-4 py-2 disabled:opacity-50">
            รันต่อแม้ไม่มี worker
          </button>
        )}
        <button type="button" onClick={() => router.push("/registry")} className="btn-secondary px-4 py-2">
          ยกเลิก
        </button>
      </div>
    </form>
  );
}
