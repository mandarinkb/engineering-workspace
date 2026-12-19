import { describe, expect, it } from "vitest";

import type { JobDefinition } from "../model/types";
import { workerStatus } from "./job-options";

const def = (workers: number | null | undefined): JobDefinition => ({
  name: "a", description: "", task_queue: "q", config_schema: [], created_at: "", updated_at: "", workers_online: workers,
});

describe("workerStatus", () => {
  it("มากกว่า 0 = online, 0 = offline, null/ไม่มีค่า = unknown", () => {
    expect(workerStatus(def(2))).toBe("online");
    expect(workerStatus(def(0))).toBe("offline");
    expect(workerStatus(def(null))).toBe("unknown");
    expect(workerStatus(def(undefined))).toBe("unknown");
  });
});
