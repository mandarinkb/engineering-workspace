// dag-layout คำนวณตำแหน่ง node ของกราฟ dependency (DAG) โดยไม่พึ่ง library: แต่ละ node มี "ชั้น" (layer)
// = ความลึกของสายที่ยาวที่สุดจาก root (node ที่ไม่รอใครอยู่ชั้น 0) และ "แถว" (row) ภายในชั้น
//
// deps[i] คือ index ของ node ที่ node i รอ ต้องชี้ไป index ที่น้อยกว่า i เท่านั้น (ตรงกับกฎของ
// backend ใน docs/specs/step-dependencies.md) จึงคำนวณ layer ได้ในรอบเดียวตามลำดับ index
export interface DagPosition {
  index: number;
  layer: number;
  row: number;
}

export interface DagLayout {
  positions: DagPosition[];
  layerCount: number;
  rowCount: number;
}

export function layoutDag(deps: number[][]): DagLayout {
  const layerOf: number[] = [];
  deps.forEach((d, i) => {
    layerOf[i] = d.length === 0 ? 0 : Math.max(...d.map((x) => layerOf[x] ?? 0)) + 1;
  });
  const layerCount = deps.length === 0 ? 0 : Math.max(...layerOf) + 1;

  // กำหนดแถวทีละชั้น: node อยากอยู่แถวเดียวกับค่าเฉลี่ยแถวของ dependency (ลดเส้นไขว้) ถ้าแถวนั้นถูกใช้แล้ว
  // ในชั้นเดียวกันให้หาแถวว่างที่ใกล้ที่สุด วนตาม index จึงได้ผลเดิมทุกครั้ง
  const rowOf: number[] = [];
  const used: Set<number>[] = Array.from({ length: layerCount }, () => new Set<number>());
  deps.forEach((d, i) => {
    const preferred = d.length === 0 ? 0 : Math.round(d.reduce((sum, x) => sum + rowOf[x], 0) / d.length);
    let row = preferred;
    for (let offset = 0; used[layerOf[i]].has(row); offset++) {
      const candidates = [preferred + offset, preferred - offset].filter((r) => r >= 0 && !used[layerOf[i]].has(r));
      if (candidates.length > 0) {
        row = candidates[0];
        break;
      }
    }
    used[layerOf[i]].add(row);
    rowOf[i] = row;
  });

  const rowCount = deps.length === 0 ? 0 : Math.max(...rowOf) + 1;
  return {
    positions: deps.map((_, i) => ({ index: i, layer: layerOf[i], row: rowOf[i] })),
    layerCount,
    rowCount,
  };
}
