# Spec: ทะเบียน Job แบบ dynamic (เพิ่ม Job ใหม่โดยไม่ต้อง deploy BOP)

> สถานะ: **accepted (2026-12-19 ผู้ใช้ตอบ "ตามที่เสนอทั้งหมด" ทุกข้อใน Open Questions)** ข้อ 5 (ช่องทางต่อ Temporal) และข้อ 7 (เปลี่ยนรหัสผ่าน) ยังเป็นงานที่ต้องทำจริงก่อนใช้งานข้ามเซิร์ฟเวอร์ · ศัพท์ตาม [GLOSSARY.md](../../GLOSSARY.md) · ต่อจาก [ADR 0005](../adr/0005-remove-external-job-bot.md) ที่เลิกให้งานรันในเครื่องเดียวกับ BOP · "Job" ใน spec นี้หมายถึง **Job Definition** (ชนิดของงานที่ลงทะเบียน) ไม่ใช่ Job เดี่ยวที่ `/jobs` ใช้เรียกการรัน Bot หนึ่งครั้ง (ดู "ศัพท์")

## Problem Statement

BOP ตั้งใจเป็นตัวกลางตัวเดียวที่ deploy ไม่บ่อย ส่วนงานจริง (เขียนด้วย Go หรือภาษาอื่น) deploy เป็น container แยกคนละเซิร์ฟเวอร์ แต่ตอนนี้:

- รายการ Bot ฝังอยู่ในโค้ด BOP (`pool.Register(...)` ใน `cmd/bop` และ `cmd/bop-worker`) เพิ่มงานใหม่ต้องแก้โค้ดแล้ว deploy BOP ใหม่
- ฟอร์ม Steps ใน dashboard ให้เลือกได้เฉพาะ Bot ที่ BOP รู้จัก (`GET /bots`) งานที่อยู่ข้างนอกใส่ `task_queue` ได้เฉพาะผ่าน API ตรงๆ และเลือกในหน้าจอไม่ได้
- ไม่มีข้อมูลว่า Job ภายนอกแต่ละตัวต้องกรอก config อะไร และไม่รู้ว่ามี worker ดึงคิวอยู่หรือไม่ ถ้าไม่มี Run จะค้างสถานะ running เงียบๆ

## Solution

**ทะเบียน Job** เก็บใน PostgreSQL แก้ได้จาก dashboard และ API ขณะระบบรันอยู่:

- Job Definition หนึ่งรายการ = ชื่อ, คำอธิบาย, task queue ที่ container ของ Job ดึงงาน, ช่อง config ที่ต้องกรอก (schema) และค่าเริ่มต้น (timeout, จำนวนครั้งที่ลอง)
- เพิ่ม/แก้/ลบได้จากหน้า dashboard ใหม่ และ container ลงทะเบียนตัวเองตอนเริ่มได้ (ด้วย token)
- ทุก Job ในทะเบียนสั่งได้ 3 ทาง: รันครั้งเดียว, เป็น Step ใน workflow, และตั้ง Schedule — จาก Job กี่ตัวและกี่ container ก็ได้ผ่าน BOP ที่เดียว
- BOP ส่งงานเข้าคิวของ Job ตามทะเบียน (กลไกเดิมคือ remote Temporal worker / `Step.TaskQueue`) และแสดงว่ามี worker ออนไลน์อยู่หรือไม่
- deploy Job ใหม่ = รัน container ของมัน (ต่อ Temporal) แล้วลงทะเบียน ไม่แตะ BOP

## ศัพท์ (ข้อเสนอเพิ่มใน GLOSSARY)

- **Job Definition (Job ในทะเบียน)**: รายการในทะเบียน อธิบายงานชนิดหนึ่งที่ container ภายนอกทำได้
- **Job** (เดิม): การสั่ง Bot ตัวเดียวรันครั้งเดียวผ่าน worker pool ใน bop-api ไม่เปลี่ยนใน spec นี้ (ดู Open Questions ข้อ 4)

## User Stories

### ลงทะเบียนและจัดการ
1. As an operator, I want to add a new Job to the registry from the dashboard without redeploying BOP, so that a newly deployed container can be used right away.
2. As an operator, I want to describe a Job's config fields (name, label, type, required), so that the dashboard builds the right form for it.
3. As an operator, I want to edit a Job's description, queue, config fields and defaults, so that I can fix mistakes and evolve the Job.
4. As an operator, I want to delete a Job from the registry, so that retired Jobs disappear from the pickers.
5. As an operator, I want the API to reject bad names, queue names, duplicate config keys and names that clash with a built-in bot, with clear messages, so that I cannot create an entry that can never work.
6. As a container owner, I want my container to register or update its own Job definition on startup using a token, so that deploying a new version needs no manual dashboard step.

### สั่งรัน
7. As an operator, I want to run any registered Job once from the dashboard with a form generated from its config fields, so that I can trigger work on demand.
8. As an operator, I want to use a registered Job as a Step in a workflow or Schedule, and mix Jobs from many different containers in one workflow, so that BOP orchestrates across servers.
9. As an operator, I want the Job's default timeout and max attempts to apply unless I override them per Step, so that I set sensible defaults once.
10. As an operator, I want the API to reject a Step that names a Job that is neither built-in nor registered, and a missing required config field, at request time, so that mistakes are caught before a run starts and not as a hung run.
11. As an operator, I want Steps that already carry an explicit `task_queue` or `k8s_job` to keep working exactly as today, so that nothing existing breaks.

### ความพร้อมใช้งาน
12. As an operator, I want to see for each Job whether a worker is currently polling its queue, so that I notice a down container before runs hang.
13. As an operator, I want a manual one-off run to be refused with a clear message when no worker is polling its queue (unless I force it), so that I do not create a run that waits forever.
14. As an operator, I want Schedules not to be blocked by that check, so that a temporarily offline container does not prevent saving a Schedule.

### ความปลอดภัย
15. As an operator, I want only a logged-in user (and, for self-registration only, the registration token) to change the registry, so that nobody else can point BOP at an arbitrary queue.
16. As an operator, I want the dashboard to warn that config values are stored in Temporal history in clear text, so that I do not put secrets in them.

## Implementation Decisions

### โมเดล
- ตาราง PostgreSQL `job_definitions` (migration 000005) และ repository แบบ memory สำหรับโหมดไม่มีฐานข้อมูล ผ่าน port ใน `internal/domain/jobdef`
- ฟิลด์: `name` (key), `description`, `task_queue`, `config_schema` (jsonb), `default_timeout_seconds` (null ได้), `default_max_attempts` (null ได้), `created_at`, `updated_at`
- กฎ: `name` ตรง `^[a-z0-9][a-z0-9-]{1,62}$` และไม่ซ้ำกับชื่อ Bot ที่ฝังอยู่ (`http-status-checker`); `task_queue` ตรง `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$` และไม่ใช่ `bop-workflows` (คิวของ worker ใน BOP เอง); config key ตรง `^[a-z][a-z0-9_]{0,63}$` ไม่ซ้ำกัน ไม่เกิน 50 ช่อง; ชนิดช่องใช้ชุดเดิมของ `bot.ConfigField` (`text`, `url`); timeout/attempts ถ้าระบุต้อง ≥ 1
- หลาย Job ใช้คิวเดียวกันได้ (container เดียวทำหลายงานโดยแยกตาม `bot_name` ใน Step)

### API (ทุก endpoint ต้องมี session ยกเว้นที่ระบุ)
- `GET /job-definitions` — รายการ พร้อม `workers_online` (จำนวน poller ของคิว หรือ null ถ้าถาม Temporal ไม่ได้)
- `GET /job-definitions/{name}`
- `PUT /job-definitions/{name}` — upsert แทนที่ทั้งก้อน (201 ถ้าสร้างใหม่, 200 ถ้าแก้) ใช้ทั้งจาก dashboard และการลงทะเบียนตัวเอง
- `DELETE /job-definitions/{name}`
- `POST /job-definitions/{name}/runs` — body `{config, timeout_seconds?, max_attempts?}` สร้าง Workflow Run หนึ่ง Step ตอบ 202 `{workflow_id, run_id}`; ไม่มี worker ออนไลน์ตอบ 409 (ข้ามได้ด้วย `?force=true`)
- การลงทะเบียนตัวเอง: `PUT /job-definitions/{name}` ยอมรับ `Authorization: Bearer <BOP_REGISTRATION_TOKEN>` แทน session **เฉพาะ PUT** (ไม่ใช้กับ DELETE และ runs) ไม่ตั้ง env = ปิดช่องทางนี้ เทียบ token แบบ constant-time

### การแปลง Step ตอนสร้าง Run/Schedule (resolution)
- ที่ `workflowrun.Service.Start` และ `schedule.Service` (create/update): สำหรับแต่ละ Step ที่ไม่มี `task_queue` และไม่มี `k8s_job`:
  - `bot_name` เป็น Bot ที่ฝังอยู่ → ไม่ทำอะไร (ทางเดิม)
  - `bot_name` อยู่ในทะเบียน → เติม `task_queue` ของ Job, เติม `timeout_seconds` / `max_attempts` ด้วยค่าเริ่มต้นเมื่อ Step ไม่ได้ระบุ, ตรวจว่ามีช่อง config บังคับครบ
  - ไม่เจอที่ไหนเลย → 400 `unknown job "<ชื่อ>"`
- Step ที่ระบุ `task_queue` หรือ `k8s_job` เอง ข้ามการค้นทะเบียนทั้งหมด (เข้ากันได้ย้อนหลัง)
- **เป็นการ "ถ่ายภาพ" ตอนสร้าง:** ค่าที่แปลงแล้วถูกเก็บใน Step (และใน Temporal Schedule) แก้ทะเบียนทีหลังจึงไม่เปลี่ยน Schedule ที่มีอยู่ จนกว่าจะบันทึก Schedule นั้นใหม่ ข้อดีคือไม่ต้องแตะตัวรัน workflow ที่ replay ต้องคงเดิม และผลของแต่ละ Run ตรวจสอบย้อนหลังได้ (ตัวเลือกที่ไม่เลือก: แปลงตอนรันผ่าน activity ที่อ่านฐานข้อมูล เปลี่ยนคิวแล้วมีผลทันทีแต่เพิ่มความซับซ้อนให้ตัวรัน)

### ความพร้อมใช้งาน
- ถามด้วย `DescribeTaskQueue` ของ Temporal SDK (คืน poller ที่เคยดึงคิวใน "ไม่กี่นาทีที่ผ่านมา" ตามเอกสารของ SDK) ชนิดคิว activity; แคชผลต่อคิว 10 วินาที และถามคู่ขนานเมื่อ list; worker ที่เพิ่งตายอาจยังแสดงออนไลน์ได้ไม่กี่นาที — เป็นค่าประมาณ ไม่ใช่การรับประกัน
- Schedule ไม่ถูกบล็อกด้วยสถานะนี้ แสดงเป็นป้ายเตือนใน dashboard เท่านั้น

### Dashboard
- หน้าใหม่ "Job Registry" (`/registry`): ตารางพร้อมป้ายออนไลน์/ออฟไลน์/ไม่ทราบ, ฟอร์มเพิ่ม/แก้ (ตัวแก้ช่อง config แบบเพิ่ม/ลบแถว), ปุ่มลบ (มีกล่องยืนยัน), ปุ่ม "รัน" เปิดฟอร์มจาก schema
- ฟอร์ม Steps (`StepsEditor`): ตัวเลือก Bot รวม Bot ที่ฝังอยู่และ Job ในทะเบียน (แยกกลุ่ม) เมื่อเลือก Job ในทะเบียน ฟอร์ม config สร้างจาก schema ของมันและโหมด "รันที่ไหน" ถูกล็อกเป็น "Job ในทะเบียน" ส่วน Step แบบกำหนด queue หรือ Kubernetes เอง ยังใช้ได้ตามเดิม
- ข้อความเตือนบนฟอร์มทะเบียนและฟอร์มรัน: ค่า config ถูกเก็บใน Temporal history แบบอ่านได้ ห้ามใส่ความลับ ให้ Job ไปอ่านความลับจาก environment ของ container ตัวเอง

### สัญญาฝั่ง container (เดิม ไม่เปลี่ยน)
- รัน Temporal worker ต่อเข้า Temporal ของ BOP บนคิวที่ลงทะเบียน, register activity ชื่อ `RunStep` รับ JSON ของ Step (`bot_name`, `config`, ...) คืนข้อความสรุป และคืน error ชนิด `ConfigError` (non-retryable) เมื่อ config ผิด ดู [REMOTE-JOB-WORKER-TODO.md](../../REMOTE-JOB-WORKER-TODO.md) ภาษาใดก็ได้ที่มี Temporal SDK
- `projects/remote-job-worker` ใช้เป็นแม่แบบ (ticket 05)

### สิ่งที่ต้องมีก่อน (infra ไม่ใช่โค้ด BOP)
- container บนเซิร์ฟเวอร์อื่นต้องต่อ Temporal frontend (`:7233`) ได้ ปัจจุบันผูกกับ `127.0.0.1` ของ Mini PC โดยตั้งใจ (Temporal ไม่มีการยืนยันตัวตน) ต้องเลือกวิธีเปิดอย่างปลอดภัยก่อนใช้งานจริง (VPN เช่น WireGuard, firewall จำกัด IP ของเซิร์ฟเวอร์ Job, หรือ mTLS ของ Temporal) ดู Open Questions ข้อ 5

## Testing Decisions

- ทดสอบพฤติกรรมผ่านชั้น usecase/HTTP ด้วย repository แบบ memory (ไม่ต้องมี Temporal): ตารางกรณีของ validation, upsert (201/200), ลบ, resolution (Bot ฝังอยู่, Job ในทะเบียน, Step ที่ระบุคิวเอง, ไม่รู้จัก, config บังคับขาด, ค่าเริ่มต้น timeout/attempts), ชนชื่อกับ Bot ที่ฝังอยู่
- ความพร้อมใช้งาน: ตัวถามคิวเป็น port ที่ fake ได้ ทดสอบ 409/`force`, ค่า null เมื่อถามไม่ได้, แคช
- token: ตรวจว่ารับเฉพาะ PUT, ปิดเมื่อไม่ตั้ง env, ปฏิเสธ token ผิดด้วยเวลาคงที่ (ใช้ `subtle.ConstantTimeCompare`)
- repository PostgreSQL ทดสอบกับ stack จริงตอน deploy (migration และ jsonb round-trip)
- Bruno: CRUD ครบ, run-once กับ Job ที่ไม่มี worker (409), สร้าง Schedule ที่ใช้ Job ในทะเบียนแล้วอ่านกลับเห็น `task_queue` ถูกเติม
- end-to-end จริง: container ตัวอย่างบน Mini PC ดึงคิวของตัวเอง ลงทะเบียนผ่าน token สั่งรันจาก dashboard ได้ผล และดับ container แล้วเห็นสถานะออฟไลน์ (ต้องทำ ticket 05 และเปิด Temporal ให้ container ต่อได้ก่อน)
- Dashboard: unit test ของ logic ฟอร์ม (รวมรายการ Bot กับทะเบียน, สร้างฟอร์มจาก schema) และเปิดดูหน้าจริงตอน deploy

## Out of Scope

- Job ที่ไม่มี Temporal SDK (เช่นเรียกผ่าน HTTP) — ทางเลือกอื่นที่ยังไม่ได้ออกแบบ
- การยืนยันตัวตนของ worker กับ Temporal (mTLS/namespace แยกต่อ Job) และสิทธิ์ละเอียดต่อผู้ใช้ ตอนนี้มีผู้ใช้เดียว
- การแปลงคิวตอนรันแทนตอนสร้าง (แก้ทะเบียนแล้ว Schedule เดิมเปลี่ยนตามทันที)
- เวอร์ชันของ Job Definition, ประวัติการแก้ไข, และการปิดใช้ชั่วคราว (ใช้การลบแทน)
- ช่องกรอกแบบ select/number/secret (มีแค่ `text` กับ `url` ตามของเดิม)
- รื้อ Bot ที่ฝังอยู่และ Job เดี่ยว (`/bots/{name}/jobs`, หน้า Jobs) — ดู Open Questions ข้อ 4

## Open Questions (ผู้ใช้เลือกตามที่แนะนำทั้งหมดแล้ว — ข้อความด้านล่างคือค่าที่ตกลง)

1. **แปลง Step ตอนสร้าง (ถ่ายภาพ) หรือตอนรัน?** แนะนำตอนสร้าง ตามเหตุผลข้างบน ข้อแลกคือเปลี่ยนคิวของ Job แล้วต้องบันทึก Schedule ที่ใช้มันใหม่
2. **นโยบายตอนไม่มี worker:** แนะนำปฏิเสธการรันครั้งเดียว (409, ข้ามได้ด้วย force) แต่ไม่บล็อกการบันทึก Schedule ตรงตามเรื่องราวข้อ 13 และ 14
3. **ลงทะเบียนตัวเองด้วย token ใน v1 เลยไหม?** ผู้ใช้ขอ "dynamic" แนะนำให้ทำ (ticket 05) แต่ token ร่วมหนึ่งตัวหมายความว่าใครถือ token ก็เพิ่ม/แก้ Job ใดก็ได้ เหมาะกับระบบผู้ใช้เดียวในเครือข่ายที่ไว้ใจ
4. **ชะตาของ `http-status-checker`, หน้า Bots/Jobs และ worker pool ใน bop-api:** ถ้า BOP ไม่ควรรันงานเองเลย ควรย้ายตัวเช็คสถานะไปเป็น Job ภายนอกตัวอย่างและเลิก Job เดี่ยวแบบ local (ผู้ใช้สั่งรันครั้งเดียวผ่าน `POST /job-definitions/{name}/runs` แทน) แนะนำแยกเป็น ADR ถัดไปหลัง spec นี้เสร็จ เพราะกระทบหน้าจอที่ใช้อยู่
5. **ช่องทางที่ container เซิร์ฟเวอร์อื่นใช้ต่อ Temporal:** เลือก VPN, firewall จำกัด IP หรือ mTLS ผู้ช่วยต้องรู้ด้วยว่าเซิร์ฟเวอร์ของ Job อยู่ในเครือข่ายเดียวกับ Mini PC หรือไม่
6. **ความลับใน config:** spec เลือกเตือนอย่างเดียว ไม่เข้ารหัส ถ้าต้องส่งความลับผ่าน BOP ได้จริงต้องออกแบบเพิ่ม
7. **รหัสผ่านเริ่มต้น `admin` / `changeme` ยังใช้อยู่จริงบน Mini PC** (ยืนยันแล้ว) ควรเปลี่ยนก่อนเปิดความสามารถนี้ เพราะผู้ล็อกอินได้จะชี้ BOP ไปคิวใดก็ได้

## Further Notes

- ที่มา: ผู้ใช้ต้องการให้ BOP เป็นตัวกลางที่ไม่ deploy ซ้ำบ่อย, เพิ่ม Job ใหม่แล้วหลาย container สั่งรันได้ผ่าน BOP ทั้งหมด และ dashboard เพิ่ม ลบ แก้ไข สั่งงานได้ (2026-12-19)
- ผู้ช่วยยังไม่ได้ลอง `DescribeTaskQueue` กับ Temporal 1.x ของระบบนี้จริง (ตรวจแค่ว่า SDK v1.47.0 มี API และเอกสารระบุว่าคืน poller ล่าสุด) ticket 03 ต้องยืนยันพฤติกรรมจริงก่อนพึ่งมัน
- Step ที่ระบุคิวเองในปัจจุบัน (ตัวอย่างใน README) ไม่ผ่านทะเบียนและทำงานต่อไปตามเดิม
