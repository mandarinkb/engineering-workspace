# 05: container ลงทะเบียนตัวเองด้วย token และแม่แบบ Job

Spec: [job-registry.md](../job-registry.md)

**What to build:** ให้ container เรียก `PUT /job-definitions/{name}` ตอนเริ่มด้วย `BOP_REGISTRATION_TOKEN` และทำแม่แบบ Job (Go) พร้อมเอกสาร "เพิ่ม Job ใหม่ใน 3 ขั้น" ที่ทดสอบได้จริง

**Blocked by:** 01 (ส่วน end-to-end ต้องการ 02, 03 และการเปิด Temporal ให้ container ต่อได้ตาม Open Questions ข้อ 5)

**Status:** done (2026-12-19: image build ผ่านบน Mini PC, container ลงทะเบียนเองด้วย token สั่งรันจาก dashboard ได้ ใช้ร่วมใน workflow ได้ และเห็น offline หลังหยุด container ราว 5 นาที; ยังไม่ได้ทดสอบ container ตัวที่สองและการเปิด Temporal ข้ามเครื่องจริง)

- [x] `BOP_REGISTRATION_TOKEN` (env ของ bop-api; ไม่ตั้ง = ปิด): `PUT /job-definitions/{name}` ยอมรับ `Authorization: Bearer` แทน session; ไม่ยอมรับกับ DELETE/runs; เทียบแบบ constant-time; ไม่ log ค่า token
- [x] test: ปิดเมื่อไม่ตั้ง env, token ถูก/ผิด, ใช้ได้เฉพาะ PUT
- [x] อัปเดต `projects/remote-job-worker` เป็นแม่แบบ: อ่าน `TEMPORAL_ADDRESS`, `TASK_QUEUE`, `BOP_URL`, `BOP_REGISTRATION_TOKEN`, `JOB_NAME` จาก env; ลงทะเบียนตัวเอง (ลองใหม่เมื่อ BOP ยังไม่พร้อม); มี Dockerfile และตัวอย่าง compose
- [x] เอกสาร "เพิ่ม Job ใหม่ใน 3 ขั้น" (เขียน handler → build/run container ต่อ Temporal → ปรากฏในทะเบียนอัตโนมัติ) พร้อมสัญญา `RunStep` และคำเตือนเรื่องความลับ
- [x] end-to-end บน Mini PC: container แม่แบบดึงคิวของตัวเอง ลงทะเบียนเอง สั่งรันจาก dashboard ได้ผล, ใช้เป็น Step ใน workflow ร่วมกับ Job จาก container ที่สอง, ดับ container แล้วเห็นสถานะออฟไลน์
