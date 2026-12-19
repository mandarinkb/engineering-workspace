import { DagGraph, StatusBadge, type BadgeTone, type DagNode } from "@/shared/ui";

import { buildDagNodes, type DagNodeData } from "../lib/pipeline";

const TONE: Record<DagNodeData["status"], BadgeTone> = {
  succeeded: "green",
  failed: "red",
  running: "yellow",
  skipped: "gray",
  pending: "gray",
};

function DagRunNode({ node }: { node: DagNodeData }) {
  return (
    <div className="flex w-full flex-col gap-1 overflow-hidden rounded-lg border border-gray-200 bg-white p-3 dark:border-gray-700 dark:bg-gray-900">
      <div className="flex items-center justify-between gap-2">
        <span className="font-mono text-xs text-gray-500 dark:text-gray-400">step {node.stepIndex}</span>
        <StatusBadge label={node.status} tone={TONE[node.status]} />
      </div>
      <p className="truncate font-mono text-sm" title={node.botName}>
        {node.botName}
      </p>
      {node.status === "skipped" && node.skippedBecause !== undefined ? (
        <p className="text-xs text-gray-500 dark:text-gray-400">ข้ามเพราะ step {node.skippedBecause} ล้มเหลว</p>
      ) : node.error ? (
        <p className="line-clamp-2 text-xs text-red-600 dark:text-red-400" title={node.error}>
          {node.error}
        </p>
      ) : node.summary ? (
        <p className="line-clamp-2 text-xs text-gray-600 dark:text-gray-300" title={node.summary}>
          {node.summary}
        </p>
      ) : null}
    </div>
  );
}

// DagRunView วาดผลของ Workflow Run ที่มี depends_on เป็นกราฟแตกแขนงตามจริง พร้อมสีสถานะรายขั้น: เขียว=สำเร็จ
// แดง=ล้มเหลว เหลือง=กำลังรัน เทา=ข้าม/ยังไม่ถึงคิว (เส้นประเข้า node ที่ถูกข้ามหรือยังไม่เริ่ม)
export function DagRunView({ steps }: { steps: Parameters<typeof buildDagNodes>[0] }) {
  const nodes = buildDagNodes(steps);
  const dagNodes: DagNode[] = nodes.map((node) => ({
    deps: node.deps,
    dashedIn: node.status === "skipped" || node.status === "pending",
    content: <DagRunNode node={node} />,
  }));
  return <DagGraph nodes={dagNodes} />;
}
