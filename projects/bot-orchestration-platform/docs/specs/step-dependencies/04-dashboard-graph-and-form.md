# 04: Dashboard — ฟอร์มเลือก dependency และผังแตกแขนง

Spec: [step-dependencies.md](../step-dependencies.md)

**What to build:** ฟอร์ม Steps เลือก "รอ step ไหน" ได้ และวาดผังแตกแขนงทั้งหน้า Workflows (`/workflows`) และหน้ารายละเอียด Workflow Run พร้อมสีสถานะรายขั้นรวม skipped และ running

**Blocked by:** 03 (ใช้ API จริง); ส่วน layout และ derive สถานะเริ่มทำคู่ขนานได้ด้วยข้อมูลตัวอย่าง

**Status:** implemented, รอ deploy และเปิดดูหน้าจริง

- [x] ฟังก์ชัน pure คำนวณ layer/ตำแหน่งจาก `depends_on` + unit test (สายตรง, แตกแขนง, join)
- [x] `StepsEditor`: กล่องติ๊ก "รอ step" ต่อ Step, Step ใหม่ติ๊กตัวก่อนหน้า, ไม่แตะ = ส่งแบบโหมดเดิมไม่แนบ field
- [x] หน้า Workflows วาดกราฟแตกแขนง (เส้นเชื่อมตาม `depends_on`)
- [x] หน้ารายละเอียด Run วาดกราฟพร้อมสถานะรายขั้น: succeeded เขียว, failed แดง, running เหลือง, skipped เทา; ไม่เดา node running จากท้ายสาย
- [x] Run เก่าที่ไม่มี `status` แสดงเหมือนเดิม (derive จาก `error`)
- [ ] (ยังไม่ได้ดูจริง) ใช้งานได้ทั้งธีมสว่างและมืด เปิดดูบนจอแคบแล้วเลื่อนซ้ายขวาได้
- [ ] deploy แล้วเปิดดูหน้าจริงด้วยผัง 5 Step ในสเปก (vitest, eslint, typecheck และ `npm run build` ผ่านแล้ว)
- [x] อัปเดต `UI-GUIDE.md`
