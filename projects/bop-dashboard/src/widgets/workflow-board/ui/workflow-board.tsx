"use client";

import Link from "next/link";

import { useSchedule, useSchedules, ScheduleStatusBadge, type ScheduleSummary } from "@/entities/schedule";
import { useWorkflowRunPage, WorkflowStatusBadge } from "@/entities/workflow-run";

import { WorkflowGraph } from "./workflow-graph";

function specLabel(s: ScheduleSummary): string {
  if (s.cron_expression) return s.cron_expression;
  if (s.interval_seconds) return `ทุก ${s.interval_seconds} วินาที`;
  return "-";
}

// WorkflowCard หนึ่งใบ = หนึ่ง Schedule: หัวการ์ดบอกสถานะ/ตารางเวลา/ผลรันล่าสุด ตัวการ์ดเป็นผัง
// steps (แยกเป็น component เพื่อให้แต่ละใบมี hook ของตัวเอง — ดูเหตุผลเดียวกับ ScheduleRow)
function WorkflowCard({ schedule }: { schedule: ScheduleSummary }) {
  const { data: detail, isLoading, isError } = useSchedule(schedule.id);
  const { data: latest } = useWorkflowRunPage({ scheduleId: schedule.id, pageSize: 1 });
  const lastRun = latest?.runs[0];

  return (
    <section className="rounded-lg border border-gray-200 dark:border-gray-700">
      <header className="flex flex-wrap items-center gap-x-4 gap-y-1 border-b border-gray-200 px-4 py-3 dark:border-gray-700">
        <Link href={`/schedules/${encodeURIComponent(schedule.id)}`} className="font-mono font-medium text-blue-600 hover:underline">
          {schedule.id}
        </Link>
        <ScheduleStatusBadge paused={schedule.paused} />
        <span className="text-sm text-gray-600 dark:text-gray-400">{specLabel(schedule)}</span>
        <span className="ml-auto flex items-center gap-2 text-sm text-gray-600 dark:text-gray-400">
          รันล่าสุด
          {lastRun ? (
            <Link href={`/workflow-runs/${encodeURIComponent(lastRun.workflow_id)}`} className="flex items-center gap-2">
              <WorkflowStatusBadge status={lastRun.status} />
              <span>{new Date(lastRun.started_at).toLocaleString()}</span>
            </Link>
          ) : (
            <span>-</span>
          )}
        </span>
      </header>
      <div className="p-4">
        {isLoading ? (
          <p className="text-sm text-gray-500">กำลังโหลด steps...</p>
        ) : isError ? (
          <p className="text-sm text-red-600">โหลด steps ไม่สำเร็จ</p>
        ) : (
          <WorkflowGraph steps={detail?.steps} />
        )}
      </div>
    </section>
  );
}

// WorkflowBoard แสดงทุก Schedule เป็นผัง workflow เรียงเป็นการ์ด — ใช้ Schedule เป็นตัวแทนของ
// "นิยาม workflow" เพราะ BOP ไม่มี entity workflow แยกต่างหาก (steps เก็บอยู่กับ Schedule ใน Temporal)
export function WorkflowBoard() {
  const { data: schedules, isLoading, isError, error } = useSchedules();

  if (isLoading) return <p className="text-gray-500">กำลังโหลด workflow...</p>;
  if (isError) return <p className="text-red-600">โหลดรายการ workflow ไม่สำเร็จ: {error.message}</p>;
  if (!schedules || schedules.length === 0) {
    return <p className="text-gray-500">ยังไม่มี workflow — สร้าง Schedule ก่อนเพื่อให้แสดงผังที่นี่</p>;
  }

  return (
    <div className="flex flex-col gap-4">
      {schedules.map((schedule) => (
        <WorkflowCard key={schedule.id} schedule={schedule} />
      ))}
    </div>
  );
}
