import { describe, expect, it } from "vitest";

import { layoutDag } from "./dag-layout";

const at = (layout: ReturnType<typeof layoutDag>, i: number) => layout.positions[i];

describe("layoutDag", () => {
  it("ไม่มี node = กราฟว่าง", () => {
    expect(layoutDag([])).toEqual({ positions: [], layerCount: 0, rowCount: 0 });
  });

  it("สายตรง: แต่ละ node อยู่ชั้นถัดไปในแถวเดียวกัน", () => {
    const l = layoutDag([[], [0], [1]]);
    expect(l.positions.map((p) => [p.layer, p.row])).toEqual([[0, 0], [1, 0], [2, 0]]);
    expect(l.layerCount).toBe(3);
    expect(l.rowCount).toBe(1);
  });

  it("แตกแขนงตามผังตัวอย่าง 5 step: 1 กับ 2 อยู่ชั้นเดียวกันคนละแถว และ 3, 4 ตามสายของตัวเอง", () => {
    const l = layoutDag([[], [0], [0], [1], [2]]);
    expect([at(l, 1).layer, at(l, 2).layer]).toEqual([1, 1]);
    expect(at(l, 1).row).not.toBe(at(l, 2).row);
    expect([at(l, 3).layer, at(l, 4).layer]).toEqual([2, 2]);
    expect(at(l, 3).row).toBe(at(l, 1).row);
    expect(at(l, 4).row).toBe(at(l, 2).row);
    expect(l.layerCount).toBe(3);
    expect(l.rowCount).toBe(2);
  });

  it("join: อยู่ชั้นถัดจาก dependency ที่ลึกที่สุด", () => {
    const l = layoutDag([[], [0], [0], [1], [1, 3]]);
    expect(at(l, 4).layer).toBe(3);
  });

  it("หลาย root อยู่ชั้น 0 คนละแถว", () => {
    const l = layoutDag([[], [], [0, 1]]);
    expect(at(l, 0).layer).toBe(0);
    expect(at(l, 1).layer).toBe(0);
    expect(at(l, 0).row).not.toBe(at(l, 1).row);
    expect(at(l, 2).layer).toBe(1);
  });

  it("ไม่มี node สองตัวอยู่ตำแหน่งเดียวกัน", () => {
    const l = layoutDag([[], [0], [0], [0], [1, 2, 3]]);
    const keys = l.positions.map((p) => `${p.layer}:${p.row}`);
    expect(new Set(keys).size).toBe(keys.length);
  });
});
