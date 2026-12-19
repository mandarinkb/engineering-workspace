# 02: รันขนานและข้าม Step ที่รอ Step ที่ล้มเหลว

Spec: [step-dependencies.md](../step-dependencies.md)

**What to build:** ตัวรัน workflow แบบใหม่ที่เริ่ม Step ที่พร้อมพร้อมกัน ข้ามสายที่ขึ้นกับ Step ที่ล้มเหลว และให้ Run เป็น failed เมื่อมี Step ล้มเหลว โดย Run เก่า/Run ที่ไม่มี `depends_on` ทำงานเหมือนเดิมทุกประการ

**Blocked by:** 01

**Status:** implemented, รอ deploy และรัน Bruno บน Mini PC

- [x] แยกทางเดิม/ทางใหม่จาก input (ไม่ใช้ `workflow.GetVersion` ดู spec) ห้ามแก้ `executeSequential` เงียบๆ
- [x] seam B (test-first): ผัง 5 Step ในสเปก สำเร็จทั้งหมด และ Step 1 กับ 2 เริ่มก่อนที่อีกตัวจะจบ (รันขนานจริง)
- [x] seam B: step 1 ล้มเหลว → step 3 ถูกข้าม, step 2 และ 4 สำเร็จ, Run เป็น failed
- [x] seam B: join (Step รอสอง Step) รอทั้งคู่ และถูกข้ามถ้าตัวใดล้มเหลว; การข้ามลามตามสาย
- [x] seam B: ไม่มี `depends_on` = ลำดับและพฤติกรรมเดิม (รวม Step ที่ล้มแล้วหยุดทั้งหมด)
- [x] **replay test:** history ของ Run แบบเดิมที่บันทึกไว้ replay กับโค้ดใหม่ได้โดยไม่ error
- [x] `max_attempts`/timeout/task queue/Kubernetes Job ทำงานในแต่ละสายเหมือนเดิม
- [x] golangci-lint ผ่าน

**ลำดับ deploy:** worker ก่อนหรือพร้อม API; ก่อน deploy ตรวจว่าไม่มี Workflow Run ค้างที่ replay ไม่ได้ (ดู Open Question ข้อ 4)
