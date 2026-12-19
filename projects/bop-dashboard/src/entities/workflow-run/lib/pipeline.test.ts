import { describe, expect, it } from "vitest";

import type { StepResult } from "../model/types";
import { buildDagNodes, buildPipelineNodes, isDagRun } from "./pipeline";

const STEPS: StepResult[] = [
  { step_index: 0, bot_name: "http-status-checker", summary: "200 OK" },
  { step_index: 1, bot_name: "remote-report", error: "exit code 1" },
];

describe("buildPipelineNodes", () => {
  it("derive สถานะ succeeded จาก step ที่ไม่มี error", () => {
    const nodes = buildPipelineNodes([STEPS[0]], "WORKFLOW_EXECUTION_STATUS_COMPLETED");
    expect(nodes[0].status).toBe("succeeded");
  });

  it("derive สถานะ failed จาก step ที่มี error", () => {
    const nodes = buildPipelineNodes([STEPS[1]], "WORKFLOW_EXECUTION_STATUS_FAILED");
    expect(nodes[0].status).toBe("failed");
  });

  it("ไม่เพิ่ม node พิเศษถ้า workflow จบไปแล้ว", () => {
    const nodes = buildPipelineNodes(STEPS, "WORKFLOW_EXECUTION_STATUS_COMPLETED");
    expect(nodes).toHaveLength(2);
  });

  it("เพิ่ม node พิเศษท้ายสุดถ้า workflow ยังรันอยู่", () => {
    const nodes = buildPipelineNodes(STEPS, "WORKFLOW_EXECUTION_STATUS_RUNNING");
    expect(nodes).toHaveLength(3);
    expect(nodes[2].status).toBe("running");
    expect(nodes[2].stepIndex).toBe(2);
  });

  it("ไม่มี step ไหนเลยแต่ workflow กำลังรันอยู่ ต้องเห็นแค่ node running ตัวเดียว", () => {
    const nodes = buildPipelineNodes([], "WORKFLOW_EXECUTION_STATUS_RUNNING");
    expect(nodes).toHaveLength(1);
    expect(nodes[0].status).toBe("running");
  });

  it("เติม node running เมื่อ status เป็นชื่อสั้นแบบที่ backend ส่งจริง (\"Running\")", () => {
    const nodes = buildPipelineNodes(STEPS, "Running");
    expect(nodes.at(-1)?.status).toBe("running");
  });
});

describe("isDagRun / buildDagNodes", () => {
  const dagResults: StepResult[] = [
    { step_index: 2, bot_name: "c", status: "succeeded", depends_on: [0], summary: "ok" },
    { step_index: 0, bot_name: "a", status: "succeeded" },
    { step_index: 1, bot_name: "b", status: "failed", depends_on: [0], error: "boom" },
    { step_index: 3, bot_name: "d", status: "skipped", depends_on: [1], skipped_because: 1 },
  ];

  it("ผลที่มี status = DAG, ผลสายตรงเก่าที่ไม่มี status = ไม่ใช่", () => {
    expect(isDagRun(dagResults)).toBe(true);
    expect(isDagRun([{ step_index: 0, bot_name: "a", summary: "ok" }])).toBe(false);
    expect(isDagRun([])).toBe(false);
  });

  it("เรียง node ตาม step_index และคงสถานะ/dependency/ต้นเหตุการข้าม", () => {
    const nodes = buildDagNodes(dagResults);
    expect(nodes.map((n) => n.stepIndex)).toEqual([0, 1, 2, 3]);
    expect(nodes.map((n) => n.status)).toEqual(["succeeded", "failed", "succeeded", "skipped"]);
    expect(nodes.map((n) => n.deps)).toEqual([[], [0], [0], [1]]);
    expect(nodes[3].skippedBecause).toBe(1);
    expect(nodes[1].error).toBe("boom");
  });

  it("ไม่แก้ array เดิม", () => {
    const copy = [...dagResults];
    buildDagNodes(dagResults);
    expect(dagResults).toEqual(copy);
  });
});
