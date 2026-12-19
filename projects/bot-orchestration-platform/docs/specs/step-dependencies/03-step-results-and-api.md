# 03: ผลลัพธ์ของ Step มีสถานะและ `depends_on`

Spec: [step-dependencies.md](../step-dependencies.md)

**What to build:** `StepResult` เพิ่ม `status` (`succeeded|failed|skipped|running`), `depends_on`, `skipped_because` และ query `steps` คืน Step ที่กำลัง running ด้วย ให้ `GET /workflow-runs/{id}` ส่งผลครบทุก Step เรียงตาม `step_index`

**Blocked by:** 02

**Status:** implemented, รอ deploy และรัน Bruno บน Mini PC

- [x] `GET /workflow-runs/{id}` ส่งทุก Step รวมที่ถูกข้ามและที่กำลัง running พร้อม `status`
- [x] `skipped` มี `skipped_because` ชี้ Step ต้นเหตุ
- [x] โหมดเดิมส่ง `depends_on` ที่ derive (`[i-1]`) เพื่อให้ client วาดผังได้เหมือนกัน
- [x] ผลของ Run เก่าที่ไม่มี `status` ยัง parse ได้ (เทสต์ด้วยข้อมูลตัวอย่างเก่า)
- [x] log ของ Step ขนานอ่านแยกต่อ Step ได้ (`GET /workflow-runs/{id}/steps/{index}/logs`) ไม่ปนกัน
- [ ] Bruno: สั่ง Workflow Run แบบแตกแขนงที่ step 1 ล้มเหลว (URL ที่ไม่มีอยู่) รอจน failed แล้วตรวจสถานะรายขั้นตามสเปก; กำหนดเวลารอให้พอดี Attempt + backoff
- [x] golangci-lint ผ่าน
