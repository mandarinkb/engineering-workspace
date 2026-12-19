# 01: Model และการตรวจ `depends_on`

Spec: [step-dependencies.md](../step-dependencies.md)

**What to build:** เพิ่ม `Step.DependsOn` และกฎการตรวจ ให้ API (Schedule และ ad-hoc Workflow Run) รับ/ตรวจ/ส่งกลับ `depends_on` โดยยังไม่เปลี่ยนวิธีรัน (ยังรันเป็นสายตรง) ใช้เป็นฐานของ ticket ถัดไป

**Blocked by:** None (can start immediately)

**Status:** implemented, รอ deploy และรัน Bruno บน Mini PC (ยังไม่ done จนกว่าจะผ่าน)

- [x] `Step.DependsOn []int` พร้อมใช้กฎ "โหมดของทั้ง Workflow" (ไม่มีเลย = โหมดเดิม; มีหนึ่งตัว = ชัดเจนทั้งหมด)
- [x] `ValidateSteps` ตอบ error สำหรับ index นอกช่วง `0 ≤ d < i`, ซ้ำ, ชี้ตัวเอง/ข้างหน้า (unit test แบบตาราง)
- [x] `POST /workflow-runs`, `POST/PUT /schedules` ตอบ 400 พร้อมข้อความ `steps[i].depends_on` เมื่อไม่ถูกต้อง
- [x] `GET /schedules/{id}` ส่ง `depends_on` กลับมาตรงกับที่ตั้ง; Schedule เดิมที่ไม่มี field ยังอ่านได้
- [ ] Bruno (เขียนแล้ว รอรันบน stack จริง): request 400 ของ `depends_on` ผิด และสร้าง Schedule แบบมี `depends_on` แล้วอ่านกลับ ตามหลักใน `bruno/README.md`
- [x] golangci-lint ผ่าน
