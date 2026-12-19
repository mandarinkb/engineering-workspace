import type { ScheduleStep } from "@/entities/schedule";

import { buildGraphNodes } from "../lib/graph-nodes";

// ลูกศรเชื่อมระหว่าง node (SVG เล็กๆ ใช้ currentColor ให้ตามสีธีม)
function Arrow() {
  return (
    <svg viewBox="0 0 32 12" className="h-3 w-8 shrink-0 text-gray-400 dark:text-gray-500" aria-hidden="true">
      <path d="M0 6h28M23 1l6 5-6 5" fill="none" stroke="currentColor" strokeWidth={1.5} strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}

function Terminal({ label }: { label: string }) {
  return (
    <span className="shrink-0 rounded-full border border-gray-300 px-3 py-1 text-xs font-medium text-gray-600 dark:border-gray-600 dark:text-gray-400">
      {label}
    </span>
  );
}

// WorkflowGraph วาด steps ของ workflow เป็นผัง: START → step 0 → step 1 → … → END
// ใช้ div + SVG ธรรมดา ไม่พึ่ง library กราฟ เพราะข้อมูลปัจจุบันเป็นสายตรงเสมอ (ดู
// lib/graph-nodes.ts) ถ้า backend รองรับ dependency แตกแขนงทีหลังค่อยพิจารณา library
export function WorkflowGraph({ steps }: { steps: ScheduleStep[] | undefined }) {
  const nodes = buildGraphNodes(steps);

  if (nodes.length === 0) {
    return <p className="text-sm text-gray-500">ไม่มีข้อมูล steps (schedule นี้อาจสร้างนอก BOP)</p>;
  }

  return (
    <ol className="flex items-center gap-2 overflow-x-auto pb-1">
      <li>
        <Terminal label="START" />
      </li>
      {nodes.map((node) => (
        <li key={node.index} className="flex items-center gap-2">
          <Arrow />
          <div className="flex min-w-52 flex-col gap-1 rounded-lg border border-gray-200 p-3 dark:border-gray-700">
            <div className="flex items-center justify-between gap-2">
              <span className="font-mono text-xs text-gray-500 dark:text-gray-400">step {node.index + 1}</span>
              <span className="rounded-full border border-gray-300 px-2 py-0.5 text-xs dark:border-gray-600">{node.modeLabel}</span>
            </div>
            <p className="truncate font-mono text-sm" title={node.botName}>
              {node.botName}
            </p>
            {node.target && (
              <p className="truncate text-xs text-gray-600 dark:text-gray-400" title={node.target}>
                → {node.target}
              </p>
            )}
            {node.configPairs.length > 0 && (
              <p className="truncate font-mono text-xs text-gray-500 dark:text-gray-400" title={node.configPairs.join("\n")}>
                {node.configPairs.join(" · ")}
              </p>
            )}
            <p className="text-xs text-gray-500 dark:text-gray-400">ลองสูงสุด {node.maxAttempts} ครั้ง</p>
          </div>
        </li>
      ))}
      <li className="flex items-center gap-2">
        <Arrow />
        <Terminal label="END" />
      </li>
    </ol>
  );
}
