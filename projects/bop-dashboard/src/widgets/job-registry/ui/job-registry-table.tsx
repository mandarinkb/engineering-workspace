"use client";

import Link from "next/link";

import { StatusBadge, type BadgeTone } from "@/shared/ui";
import { useJobDefinitions, workerStatus, type JobDefinition, type WorkerStatus } from "@/entities/job-definition";
import { useDeleteJobDefinition } from "@/features/job-definition-form";

const STATUS_META: Record<WorkerStatus, { label: (def: JobDefinition) => string; tone: BadgeTone; hint: string }> = {
  online: { label: (d) => `online (${d.workers_online})`, tone: "green", hint: "มี worker ดึงคิวนี้อยู่ในไม่กี่นาทีที่ผ่านมา" },
  offline: { label: () => "offline", tone: "red", hint: "ไม่มี worker ดึงคิวนี้ ถ้าสั่งรัน งานจะรอจนกว่า container ของ Job จะเริ่ม" },
  unknown: { label: () => "unknown", tone: "gray", hint: "ถามสถานะจาก Temporal ไม่ได้" },
};

function WorkerBadge({ def }: { def: JobDefinition }) {
  const meta = STATUS_META[workerStatus(def)];
  return (
    <span title={meta.hint}>
      <StatusBadge label={meta.label(def)} tone={meta.tone} />
    </span>
  );
}

function Row({ def }: { def: JobDefinition }) {
  const remove = useDeleteJobDefinition();
  const href = encodeURIComponent(def.name);

  function onDelete() {
    if (!confirm(`ลบ Job "${def.name}" ออกจากทะเบียน?\nSchedule ที่สร้างไปแล้วยังทำงานต่อได้ (เก็บคิวไว้ในตัวเอง) แต่เลือก Job นี้ในฟอร์มใหม่ไม่ได้`)) {
      return;
    }
    remove.mutate(def.name);
  }

  return (
    <tr className="border-b border-gray-100 hover:bg-gray-50 dark:border-gray-800 dark:hover:bg-gray-800/50">
      <td className="px-4 py-2.5">
        <Link href={`/registry/${href}/edit`} className="font-mono text-blue-600 hover:underline">
          {def.name}
        </Link>
        {def.description && <p className="max-w-md truncate text-xs text-gray-500" title={def.description}>{def.description}</p>}
      </td>
      <td className="px-4 py-2.5 font-mono text-gray-600 dark:text-gray-400">{def.task_queue}</td>
      <td className="px-4 py-2.5">
        <WorkerBadge def={def} />
      </td>
      <td className="px-4 py-2.5 text-gray-500">{def.config_schema.length === 0 ? "-" : def.config_schema.map((f) => f.key).join(", ")}</td>
      <td className="px-4 py-2.5">
        <div className="flex gap-2">
          <Link href={`/registry/${href}/run`} className="btn-primary px-2 py-1 text-xs">
            รัน
          </Link>
          <Link href={`/registry/${href}/edit`} className="btn-secondary px-2 py-1 text-xs">
            แก้ไข
          </Link>
          <button type="button" onClick={onDelete} disabled={remove.isPending} className="btn-danger-outline px-2 py-1 text-xs disabled:opacity-40">
            ลบ
          </button>
        </div>
        {remove.isError && <p className="mt-1 text-xs text-red-600">{remove.error.message}</p>}
      </td>
    </tr>
  );
}

// JobRegistryTable แสดง Job ที่ลงทะเบียนไว้ พร้อมสถานะ worker และปุ่ม รัน / แก้ไข / ลบ
export function JobRegistryTable() {
  const { data, isLoading, isError, error } = useJobDefinitions();

  if (isLoading) return <p className="text-gray-500">กำลังโหลดทะเบียน Job...</p>;
  if (isError) return <p className="text-red-600">โหลดทะเบียน Job ไม่สำเร็จ: {error.message}</p>;
  if (!data || data.length === 0) {
    return (
      <p className="text-gray-500">
        ยังไม่มี Job ในทะเบียน — กด &quot;+ เพิ่ม Job&quot; หรือให้ container ลงทะเบียนตัวเองด้วย token (ดู README ของ remote-job-worker)
      </p>
    );
  }

  return (
    <div className="table-card">
      <div className="overflow-x-auto">
        <table className="w-full border-collapse text-left text-sm">
          <thead>
            <tr className="border-b border-gray-200 text-gray-600 dark:border-gray-700 dark:text-gray-400">
              <th className="px-4 py-2.5">ชื่อ</th>
              <th className="px-4 py-2.5">Task queue</th>
              <th className="px-4 py-2.5">Worker</th>
              <th className="px-4 py-2.5">ช่อง config</th>
              <th className="px-4 py-2.5">การจัดการ</th>
            </tr>
          </thead>
          <tbody>
            {data.map((def) => (
              <Row key={def.name} def={def} />
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
