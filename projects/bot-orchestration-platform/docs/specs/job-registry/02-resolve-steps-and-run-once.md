# 02: ใช้ Job ในทะเบียนเป็น Step, Schedule และรันครั้งเดียว

Spec: [job-registry.md](../job-registry.md)

**What to build:** เมื่อสร้าง Workflow Run หรือ Schedule (สร้าง/แก้) ให้แปลง Step ที่ชื่อ Job อยู่ในทะเบียนเป็น Step ที่มี `task_queue` และค่าเริ่มต้นครบ ตรวจ config บังคับ ปฏิเสธชื่อที่ไม่รู้จัก และเพิ่ม endpoint รัน Job หนึ่งครั้ง

**Blocked by:** 01

**Status:** done (deploy แล้ว 2026-12-19: Bruno ผ่านทั้งหมด และ end-to-end จริงกับ container แม่แบบบน Mini PC: รัน PING ได้ pong, workflow แตกแขนงที่ผสม Job ภายนอกกับ http-status-checker สำเร็จ)

- [x] resolution ใน `workflowrun.Service.Start` และ `schedule.Service` (create และ update) ตามกฎใน spec: Bot ฝังอยู่ผ่านเหมือนเดิม, Job ในทะเบียนเติม `task_queue` / timeout / attempts (ไม่ทับค่าที่ Step ระบุเอง), ช่อง config บังคับขาด = 400 ระบุชื่อช่อง, ไม่รู้จัก = 400 `unknown job`
- [x] Step ที่มี `task_queue` หรือ `k8s_job` อยู่แล้วข้ามทะเบียนทั้งหมด (test ยืนยันว่าตัวอย่างใน README และ Schedule ที่มีอยู่ไม่เปลี่ยน)
- [x] `GET /schedules/{id}` อ่านกลับเห็น `task_queue` ที่ถูกเติม และ Schedule ที่สร้างไว้ก่อนแก้ทะเบียนไม่เปลี่ยนค่า (test "ถ่ายภาพ")
- [x] `POST /job-definitions/{name}/runs` สร้าง Workflow Run หนึ่ง Step ตอบ 202 `{workflow_id, run_id}`, 404 ถ้าไม่มี Job, 400 ถ้า config ไม่ครบ
- [x] test ผ่าน seam usecase/HTTP + replay test เดิมยังผ่าน (ไม่แตะตัวรัน workflow) + lint ผ่าน
- [x] Bruno: สร้าง Schedule ที่ใช้ Job ในทะเบียนแล้วอ่านกลับ, Step ที่ไม่รู้จัก = 400, Step ที่ระบุคิวเองยังผ่าน, run-once สร้าง Run ได้
- [x] end-to-end จริงกับ worker ตัวอย่าง (ต้องรอ ticket 05 และข้อ 5 ใน Open Questions)
