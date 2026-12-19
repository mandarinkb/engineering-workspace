import { useBots } from "@/entities/bot";
import { useJobDefinitions } from "@/entities/job-definition";
import { resolveDependencies, type ScheduleStep } from "@/entities/schedule";
import { DagGraph, type DagNode } from "@/shared/ui";

import { buildGraphNodes } from "../lib/graph-nodes";

function Terminal({ label }: { label: string }) {
  return (
    <div className="flex w-full items-center justify-center">
      <span className="rounded-full border border-gray-300 px-3 py-1 text-xs font-medium text-gray-600 dark:border-gray-600 dark:text-gray-400">
        {label}
      </span>
    </div>
  );
}

// WorkflowGraph วาด steps ของ workflow เป็นกราฟ: START → step ที่เป็น root … → END โดยเส้นเชื่อมตาม
// depends_on (ไม่มี depends_on เลย = สายตรงเหมือนเดิม) Step ที่ไม่มีใครรอ (ปลายสาย) ต่อเข้า END
// ใช้ div + SVG ผ่าน DagGraph ไม่พึ่ง library กราฟ — ดู docs/specs/step-dependencies.md ฝั่ง backend
export function WorkflowGraph({ steps }: { steps: ScheduleStep[] | undefined }) {
  const nodes = buildGraphNodes(steps);
  // รู้จักชื่อไหนบ้าง: Bot ที่ฝังอยู่ + Job ในทะเบียน — Step ที่ส่งไปคิวภายนอกแต่ชื่อไม่อยู่ในทั้งสองกลุ่ม (เช่น Job ที่ถูกลบจาก
  // ทะเบียนไปแล้ว หรือระบุคิวเองตั้งแต่แรก) ติดป้ายบอกไว้ ยังทำงานได้ตามเดิมเพราะ Step เก็บคิวไว้เอง
  const { data: bots } = useBots();
  const { data: jobDefs } = useJobDefinitions();
  const known = new Set([...(bots ?? []).map((b) => b.name), ...(jobDefs ?? []).map((d) => d.name)]);
  const listsLoaded = bots !== undefined && jobDefs !== undefined;

  if (nodes.length === 0) {
    return <p className="text-sm text-gray-500">ไม่มีข้อมูล steps (schedule นี้อาจสร้างนอก BOP)</p>;
  }

  const deps = resolveDependencies(steps ?? []);
  const isLeaf = nodes.map((_, i) => !deps.some((d) => d.includes(i)));

  // index 0 = START, 1..n = steps (ขยับไป +1), n+1 = END
  const dagNodes: DagNode[] = [
    { deps: [], content: <Terminal label="START" /> },
    ...nodes.map((node, i) => ({
      deps: deps[i].length === 0 ? [0] : deps[i].map((d) => d + 1),
      content: (
        <div className="flex w-full flex-col gap-1 overflow-hidden rounded-lg border border-gray-200 bg-white p-3 dark:border-gray-700 dark:bg-gray-900">
          <div className="flex items-center justify-between gap-2">
            <span className="font-mono text-xs text-gray-500 dark:text-gray-400">step {node.index + 1}</span>
            <span className="rounded-full border border-gray-300 px-2 py-0.5 text-xs dark:border-gray-600">{node.modeLabel}</span>
          </div>
          <p className="truncate font-mono text-sm" title={node.botName}>
            {node.botName}
          </p>
          {(node.target || node.configPairs.length > 0) && (
            <p
              className="truncate font-mono text-xs text-gray-500 dark:text-gray-400"
              title={[node.target && `→ ${node.target}`, ...node.configPairs].filter(Boolean).join("\n")}
            >
              {[node.target && `→ ${node.target}`, ...node.configPairs].filter(Boolean).join(" · ")}
            </p>
          )}
          <p className="truncate text-xs text-gray-500 dark:text-gray-400">
            ลองสูงสุด {node.maxAttempts} ครั้ง
            {listsLoaded && node.mode === "remote_task_queue" && !known.has(node.botName) && (
              <span className="text-amber-700 dark:text-amber-400" title="ชื่อนี้ไม่อยู่ในทะเบียน Job (อาจถูกลบแล้ว หรือระบุคิวเอง) Step ยังรันต่อได้ตามคิวที่เก็บไว้">
                {" "}
                · ไม่อยู่ในทะเบียน
              </span>
            )}
          </p>
        </div>
      ),
    })),
    {
      deps: nodes.flatMap((_, i) => (isLeaf[i] ? [i + 1] : [])),
      content: <Terminal label="END" />,
    },
  ];

  return <DagGraph nodes={dagNodes} />;
}
