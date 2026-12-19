# Spec: แจ้งเตือน Workflow Run ที่ล้มเหลวผ่าน Webhook

> สถานะ: accepted (2026-12-19 ผู้ใช้เลือก "Webhook ทั่วไป") · ศัพท์ตาม [GLOSSARY.md](../../GLOSSARY.md)

## Problem Statement

Schedule ที่รันตอนไม่มีใครดูหน้า dashboard ล้มเหลวเงียบๆ ผู้ใช้ต้องเปิดหน้า Overview เองถึงจะรู้

## Solution

bop-api ตรวจ Workflow Run ที่ล้มเหลวเป็นระยะ และ POST JSON ไปที่ URL ที่ตั้งไว้ครั้งละหนึ่งการแจ้งเตือนต่อหนึ่ง Run ผู้ใช้ต่อกับ Discord, Slack, n8n หรือสคริปต์ของตัวเองได้

## Implementation Decisions

- ตั้งค่าผ่าน env ของ bop-api: `BOP_FAILURE_WEBHOOK_URL` (ว่าง = ปิดฟีเจอร์), `BOP_FAILURE_WEBHOOK_INTERVAL_SECONDS` (ค่าเริ่มต้น 30), `BOP_FAILURE_WEBHOOK_COOLDOWN_SECONDS` (ค่าเริ่มต้น 600), ลิงก์ไปหน้ารายละเอียดใช้ `BOP_DASHBOARD_ORIGIN` ที่มีอยู่แล้ว URL ของ webhook เป็นความลับ (มักมี token) ตั้งในไฟล์นอก repo เท่านั้น
- ตรวจด้วย **การ poll ใน bop-api** (เหมือนงานลบ log ตามอายุ) ไม่แก้ตัว workflow ของ Temporal เพื่อไม่แตะตัวรันที่ replay ต้องคงเดิม
- "ล้มเหลว" = กลุ่ม `failed` ของ API (failed, terminated, timed out) ไม่รวม cancelled
- **cursor = เวลาจบของ Run ล่าสุดที่จัดการแล้ว** เก็บใน PostgreSQL (ตาราง `failure_notify_cursor` มีแถวเดียว) เพื่อให้ restart/deploy ไม่ทำให้พลาดและไม่ส่งซ้ำ ไม่ตั้ง `BOP_DATABASE_URL` = เก็บในหน่วยความจำ (หายเมื่อ restart)
- **เริ่มครั้งแรก (ยังไม่มี cursor) = ตั้ง cursor เป็นเวลาปัจจุบัน** ไม่แจ้งเตือนประวัติเก่า
- ส่งเรียงจาก Run ที่จบก่อน ถ้าส่งไม่สำเร็จ (error หรือ non-2xx) หยุดแล้วลองใหม่รอบหน้า (at-least-once, cursor ขยับเฉพาะตัวที่ส่งสำเร็จ)
- Temporal เรียงรายการตามเวลาเริ่ม ไม่ใช่เวลาจบ จึงไล่หน้าจนเจอ Run ที่เริ่มก่อน cursor เกิน 1 ชั่วโมง (สมมติว่า Run ไม่ยาวเกิน 1 ชั่วโมง) และไล่ไม่เกิน 10 หน้าต่อรอบ
- **กันท่วม:** (1) ถ้ามีมากกว่า 20 Run รอแจ้งในรอบเดียว (เช่นหลังระบบล่มนาน) ส่งข้อความสรุปเดียวแทนรายตัว (2) Schedule เดียวกัน (หรือชื่อ workflow เดียวกันสำหรับ Run ที่สั่งเอง) แจ้งซ้ำได้อย่างเร็วทุก cooldown (10 นาที) Run ที่ถูกกดไว้นับรวมแล้วใส่ใน `suppressed` ของการแจ้งครั้งถัดไป cooldown เก็บในหน่วยความจำ
- payload (JSON, `Content-Type: application/json`): `event` (`workflow_run.failed` หรือ `workflow_runs.failed_summary`), `text` และ `content` (ข้อความสรุปอ่านง่าย: `text` สำหรับ Slack, `content` สำหรับ Discord), `workflow_id`, `run_id`, `workflow_name`, `schedule_id`, `status`, `started_at`, `ended_at`, `url`, `failed_steps` (`index`, `bot_name`, `error`), `suppressed`; แบบสรุปมี `count` และ `since`
- ผู้ส่ง HTTP มี timeout 10 วินาที, ไม่ตาม redirect, ไม่ log URL (มี token)

## Testing Decisions

- ทดสอบ usecase ด้วย fake (รายการ Run, ผู้ส่ง, cursor, นาฬิกา) ไม่ใช้ Temporal จริง: ครั้งแรกไม่ส่งประวัติ, ส่งเฉพาะที่จบหลัง cursor เรียงเก่าไปใหม่, ส่งล้มแล้วไม่ขยับ cursor และลองใหม่, สรุปเมื่อเกิน 20, cooldown, ไม่ส่งซ้ำ, error ของรายการไม่ทำให้ cursor ขยับ
- ทดสอบผู้ส่งด้วย `httptest` (payload, non-2xx เป็น error, ไม่ตาม redirect)
- ทดสอบ repository ของ cursor แบบ memory; ของ PostgreSQL ทดสอบบน stack จริงตอน deploy

## Out of Scope

- ช่องทางเฉพาะ (LINE, Telegram) หลายปลายทาง และการตั้งค่าผ่านหน้า dashboard
- แจ้งเตือนเมื่อ Run สำเร็จ หรือเมื่อ Schedule ไม่รันตามเวลา
- ลองใหม่แบบ backoff ซับซ้อน (ลองใหม่ทุกรอบ poll เท่านั้น)

## Further Notes

- ผู้ใช้เลือกแจ้งเตือนผ่าน webhook ทั่วไปเพราะ LINE Notify ปิดบริการแล้ว (ข้อมูลทั่วไป ผู้ช่วยยังไม่ได้ตรวจกับเอกสาร)
- ข้อจำกัดที่ยอมรับ: Run สองตัวที่จบในเวลาเดียวกันเป๊ะ (ระดับนาโนวินาที) อาจถูกข้ามตัวหนึ่ง ซึ่งความน่าจะเป็นต่ำมาก
