import { describe, expect, it } from "vitest";

import { buildGraphNodes, DEFAULT_MAX_ATTEMPTS, dispatchModeOf } from "./graph-nodes";

describe("dispatchModeOf", () => {
  it("ไม่มี task_queue/k8s_job = local", () => {
    expect(dispatchModeOf({ bot_name: "a", config: {} })).toBe("local");
  });
  it("มี task_queue = remote_task_queue", () => {
    expect(dispatchModeOf({ bot_name: "a", config: {}, task_queue: "q" })).toBe("remote_task_queue");
  });
  it("มี k8s_job = k8s_job", () => {
    expect(dispatchModeOf({ bot_name: "a", config: {}, k8s_job: { image: "img" } })).toBe("k8s_job");
  });
});

describe("buildGraphNodes", () => {
  it("steps ว่างหรือไม่มี = ไม่มี node", () => {
    expect(buildGraphNodes(undefined)).toEqual([]);
    expect(buildGraphNodes([])).toEqual([]);
  });

  it("เรียง node ตามลำดับ step และใส่ค่า retry เริ่มต้นเมื่อไม่ระบุ", () => {
    const nodes = buildGraphNodes([
      { bot_name: "http-status-checker", config: { url: "https://example.com" } },
      { bot_name: "remote-report", config: {}, task_queue: "remote", max_attempts: 5 },
    ]);
    expect(nodes.map((n) => n.botName)).toEqual(["http-status-checker", "remote-report"]);
    expect(nodes[0].maxAttempts).toBe(DEFAULT_MAX_ATTEMPTS);
    expect(nodes[1].maxAttempts).toBe(5);
    expect(nodes[1].target).toBe("remote");
    expect(nodes[0].configPairs).toEqual(["url=https://example.com"]);
  });

  it("ตัดค่า config ที่ยาวเกินไป", () => {
    const [node] = buildGraphNodes([{ bot_name: "a", config: { k: "x".repeat(100) } }]);
    expect(node.configPairs[0].length).toBeLessThan(40);
    expect(node.configPairs[0].endsWith("…")).toBe(true);
  });
});
