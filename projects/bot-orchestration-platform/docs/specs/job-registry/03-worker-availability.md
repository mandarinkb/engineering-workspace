# 03: ความพร้อมใช้งานของ Job (มี worker ดึงคิวอยู่ไหม)

Spec: [job-registry.md](../job-registry.md)

**What to build:** ถาม Temporal ว่าคิวของแต่ละ Job มี poller หรือไม่ แสดงใน list และใช้ปฏิเสธการรันครั้งเดียวที่จะค้างแน่ๆ

**Blocked by:** 01 (ส่วนปฏิเสธการรันต้องมี 02)

**Status:** done (ยืนยันกับ Temporal จริงแล้ว ดูผลวัดด้านล่าง)

- [x] ยืนยันพฤติกรรมจริงของ `DescribeTaskQueue` กับ Temporal ของระบบนี้ก่อน (เปิด worker ตัวอย่าง/ปิด แล้วดูผล และ lag หลังปิด) บันทึกผลใน ticket นี้ถ้าไม่เป็นไปตามที่ spec สมมติ ให้กลับไปตัดสินใจใหม่ก่อนทำต่อ
- [x] port สำหรับถามคิว (fake ได้) + implementation ของ Temporal; แคชต่อคิว 10 วินาที; ถามคู่ขนานตอน list; ถามไม่ได้ = `workers_online: null`
- [x] `GET /job-definitions` และ `GET /job-definitions/{name}` ส่ง `workers_online`
- [x] `POST /job-definitions/{name}/runs` ตอบ 409 เมื่อ `workers_online` เป็น 0 ยกเว้น `?force=true`; null (ถามไม่ได้) ไม่บล็อก
- [x] การสร้าง/แก้ Schedule ไม่ถูกบล็อกด้วยสถานะนี้
- [x] test: ออนไลน์, ออฟไลน์ (409 / force), ไม่ทราบ, แคช, Schedule ไม่ถูกบล็อก
- [x] Bruno: run-once กับ Job ที่ไม่มี worker ได้ 409 และ `force` ผ่าน

## ผลที่วัดได้กับ Temporal จริง (2026-12-19)

- คิวที่ไม่เคยมี worker: `DescribeTaskQueue` ตอบ 0 poller (ไม่ใช่ error) และการรันครั้งเดียวถูกปฏิเสธ 409
- container ขึ้น: ภายในไม่กี่วินาทีหลังลงทะเบียน `workers_online` เป็น 1
- **หลังหยุด container Temporal ยังนับ poller อยู่ราว 5 นาที** (วัดได้ 1 ที่ 288 วินาที และ 0 ที่ 303 วินาที) ป้าย online จึงล่าช้าได้ถึงราว 5 นาทีหลัง worker ดับ ไม่ใช่การยืนยันว่าพร้อมรับงานเดี๋ยวนี้ ตามที่ spec ระบุว่าเป็นค่าประมาณ
