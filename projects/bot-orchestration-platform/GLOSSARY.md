# Bot Orchestration Platform (BOP)

ระบบสั่งงาน bot ให้รันเดี่ยว รันเป็นลำดับขั้นตอน หรือรันตามตารางเวลา แบบ Control-M ขนาดเล็ก — ครอบคลุมทั้ง backend และ dashboard

## Language

### งานที่รัน

**Bot**:
หน่วยงานหนึ่งชนิดที่ระบบรู้จักและสั่งรันได้ พร้อมรายการ config ที่ต้องกรอก
_Avoid_: Task, worker

**Job**:
การสั่ง Bot หนึ่งตัวให้รันครั้งเดียวแบบเดี่ยวๆ ไม่ได้อยู่ใน Workflow
_Avoid_: Task, run (เมื่อหมายถึง Job)

**Job Definition (Job ในทะเบียน)**:
รายการในทะเบียน Job ที่อธิบายงานชนิดหนึ่งซึ่ง container ภายนอกทำได้ — ชื่อ, task queue ที่ container ดึงงาน, ช่อง config ที่ต้องกรอก และค่าเริ่มต้น (timeout, จำนวนครั้งที่ลอง) เพิ่ม/แก้/ลบได้ขณะระบบรันโดยไม่ต้อง deploy BOP ต่างจาก **Job** ที่เป็นการรันครั้งเดียว และต่างจาก **Bot** ที่ฝังอยู่ในโค้ด BOP (ดู [spec](docs/specs/job-registry.md))
_Avoid_: Job (เมื่อหมายถึงรายการในทะเบียน ให้ใช้ "Job Definition" หรือ "Job ในทะเบียน" เพื่อไม่สับสนกับ Job เดี่ยว)

**Workflow**:
ชุดของ Step ที่เรียงลำดับตายตัว รันต่อกันทีละ Step
_Avoid_: Pipeline, flow (Flow สงวนไว้สำหรับ Flow Control ใน Phase 3)

**Step**:
การรัน Bot หนึ่งครั้งในตำแหน่งหนึ่งของ Workflow — Step ไม่ใช่ Job
_Avoid_: Task, stage

**Workflow Run**:
การรัน Workflow หนึ่งครั้ง ไม่ว่าจะมาจาก Schedule หรือสั่งรันเองทันที
_Avoid_: Execution (ใช้เฉพาะเมื่อพูดถึงกลไกของ Temporal), run เฉยๆ

**Attempt**:
การลองรัน Step หนึ่งครั้ง — Step หนึ่งอาจมีหลาย Attempt ก่อนจะสำเร็จหรือล้มเหลว
_Avoid_: Try, retry (retry คือ Attempt ที่สองขึ้นไป)

**Failed Step**:
Step ที่ Attempt ครบจำนวนที่กำหนดแล้วยังไม่สำเร็จ หรือเจอข้อผิดพลาดที่ลองใหม่ก็ไม่หาย เช่น config ผิด — ทำให้ Workflow Run นั้นล้มเหลวและ Step ถัดไปไม่ถูกรัน

### ตารางเวลา

**Schedule**:
กฎที่สั่งให้ Workflow รันซ้ำตามช่วงเวลาหรือ cron expression
_Avoid_: Cron job, timer

**Missed Run**:
รอบของ Schedule ที่ถึงเวลาแล้วแต่ไม่ได้รัน เพราะระบบไม่ทำงานในขณะนั้น

**Catch-up Window**:
ระยะเวลาย้อนหลังที่ Missed Run ยังถูกรันชดเชยเมื่อระบบกลับมา — Missed Run ที่เก่ากว่านี้ถูกข้าม
_Avoid_: Grace period

**Backfill**:
การสั่งรัน Schedule ย้อนหลังในช่วงเวลาที่ผู้ใช้ระบุเอง — ต่างจาก Catch-up Window ที่เกิดอัตโนมัติ

### การเข้าถึง

**Session**:
สถานะการ login ของผู้ใช้ BOP เก็บใน cookie `bop_session` ที่ `bop-api` ออกให้ และตรวจด้วย `GET /me`
