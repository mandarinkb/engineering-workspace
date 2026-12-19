# 03: ความพร้อมใช้งานของ Job (มี worker ดึงคิวอยู่ไหม)

Spec: [job-registry.md](../job-registry.md)

**What to build:** ถาม Temporal ว่าคิวของแต่ละ Job มี poller หรือไม่ แสดงใน list และใช้ปฏิเสธการรันครั้งเดียวที่จะค้างแน่ๆ

**Blocked by:** 01 (ส่วนปฏิเสธการรันต้องมี 02)

**Status:** implemented, รอ deploy: ต้องยืนยันพฤติกรรมจริงของ `DescribeTaskQueue` บน Temporal ของระบบนี้ก่อนนับว่า done

- [ ] ยืนยันพฤติกรรมจริงของ `DescribeTaskQueue` กับ Temporal ของระบบนี้ก่อน (เปิด worker ตัวอย่าง/ปิด แล้วดูผล และ lag หลังปิด) บันทึกผลใน ticket นี้ถ้าไม่เป็นไปตามที่ spec สมมติ ให้กลับไปตัดสินใจใหม่ก่อนทำต่อ
- [x] port สำหรับถามคิว (fake ได้) + implementation ของ Temporal; แคชต่อคิว 10 วินาที; ถามคู่ขนานตอน list; ถามไม่ได้ = `workers_online: null`
- [x] `GET /job-definitions` และ `GET /job-definitions/{name}` ส่ง `workers_online`
- [x] `POST /job-definitions/{name}/runs` ตอบ 409 เมื่อ `workers_online` เป็น 0 ยกเว้น `?force=true`; null (ถามไม่ได้) ไม่บล็อก
- [x] การสร้าง/แก้ Schedule ไม่ถูกบล็อกด้วยสถานะนี้
- [x] test: ออนไลน์, ออฟไลน์ (409 / force), ไม่ทราบ, แคช, Schedule ไม่ถูกบล็อก
- [ ] Bruno: run-once กับ Job ที่ไม่มี worker ได้ 409 และ `force` ผ่าน
