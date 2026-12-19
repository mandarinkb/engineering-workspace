import type { ReactNode } from "react";

import { layoutDag } from "@/shared/lib/dag-layout";

export interface DagNode {
  // deps = index ของ node ที่ node นี้รอ (ชี้ index ที่น้อยกว่าของตัวเองเท่านั้น)
  deps: number[];
  content: ReactNode;
  // เส้นที่เข้ามาหา node นี้วาดเป็นเส้นประ (ใช้กับ step ที่ถูกข้ามหรือยังไม่ได้เริ่ม)
  dashedIn?: boolean;
}

// ขนาดคงที่ต่อ node เพื่อคำนวณเส้นเชื่อมจากพิกัดได้ตรงๆ โดยไม่ต้องวัด DOM (วาดฝั่ง server ได้และไม่กระพริบ)
const NODE_WIDTH = 224;
const NODE_HEIGHT = 112;
const COL_GAP = 48;
const ROW_GAP = 16;

// DagGraph วาดกราฟ dependency: node เป็น div วางตามตำแหน่งจาก layoutDag และเส้นเชื่อมเป็น SVG โค้ง
// (ขวากลางของ node ที่ถูกรอ → ซ้ายกลางของ node ที่รอ) เลื่อนซ้ายขวาได้เมื่อกว้างเกินจอ
export function DagGraph({ nodes }: { nodes: DagNode[] }) {
  const layout = layoutDag(nodes.map((n) => n.deps));
  const width = layout.layerCount * NODE_WIDTH + Math.max(layout.layerCount - 1, 0) * COL_GAP;
  const height = layout.rowCount * NODE_HEIGHT + Math.max(layout.rowCount - 1, 0) * ROW_GAP;
  const x = (layer: number) => layer * (NODE_WIDTH + COL_GAP);
  const y = (row: number) => row * (NODE_HEIGHT + ROW_GAP);

  return (
    <div className="overflow-x-auto pb-1">
      <div className="relative" style={{ width, height }}>
        <svg width={width} height={height} className="absolute inset-0 text-gray-400 dark:text-gray-500" aria-hidden="true">
          {nodes.flatMap((node, i) =>
            node.deps.map((d) => {
              const from = layout.positions[d];
              const to = layout.positions[i];
              const x1 = x(from.layer) + NODE_WIDTH;
              const y1 = y(from.row) + NODE_HEIGHT / 2;
              const x2 = x(to.layer);
              const y2 = y(to.row) + NODE_HEIGHT / 2;
              const mid = (x1 + x2) / 2;
              return (
                <path
                  key={`${d}-${i}`}
                  d={`M${x1} ${y1} C${mid} ${y1} ${mid} ${y2} ${x2 - 6} ${y2}`}
                  fill="none"
                  stroke="currentColor"
                  strokeWidth={1.5}
                  strokeDasharray={node.dashedIn ? "4 4" : undefined}
                  markerEnd="url(#dag-arrow)"
                />
              );
            }),
          )}
          <defs>
            <marker id="dag-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto">
              <path d="M0 0L8 4L0 8z" fill="currentColor" />
            </marker>
          </defs>
        </svg>
        {nodes.map((node, i) => {
          const p = layout.positions[i];
          return (
            <div
              key={i}
              className="absolute flex items-stretch"
              style={{ left: x(p.layer), top: y(p.row), width: NODE_WIDTH, height: NODE_HEIGHT }}
            >
              {node.content}
            </div>
          );
        })}
      </div>
    </div>
  );
}
