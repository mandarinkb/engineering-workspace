# Spec: Step Dependency (Step รอ Step อื่น และรันขนานกันได้)

> สถานะ: **accepted (2026-12-19: ผู้ใช้ตอบ "ตามที่เสนอ" ข้อ 1 ถึง 3)** · ข้อ 4 และ 5 ใน Open Questions ยังเป็นข้อสมมติที่ต้องตรวจตอนทำ ticket 02 · ศัพท์ตาม [GLOSSARY.md](../../GLOSSARY.md) · ต่อยอดจาก [backend-reliability.md](backend-reliability.md) (Attempt และ Failed Step)

## Problem Statement

Workflow ของ BOP รัน Step เรียงเป็นเส้นตรงเสมอ (`for i, step := range wf.Steps` ใน `internal/external/temporal/workflow.go`) Step ถัดไปเริ่มเมื่อ Step ก่อนหน้าสำเร็จ และถ้า Step ใดล้มเหลว Step ที่เหลือทั้งหมดไม่ถูกรัน ผู้ใช้ที่ต้องการงานแบบแตกแขนงทำไม่ได้ ตัวอย่างจริงที่ขอมา:

```
        ┌─ step 1 ─ step 3
step 0 ─┤
        └─ step 2 ─ step 4
```

- step 1 และ 2 รอเฉพาะ step 0 และรันขนานกัน
- step 3 รอเฉพาะ step 1, step 4 รอเฉพาะ step 2
- ถ้า step 1 ล้มเหลว: step 3 ถูกข้าม แต่ step 2 และ 4 ต้องรันต่อ เพราะไม่ได้ขึ้นกับ step 1

ปัจจุบันถ้าส่ง 5 Step ตามนี้ ได้ผลเป็นสายตรง 0→1→2→3→4 และการล้มเหลวของ step 1 หยุดทุกอย่าง

## Solution

- Step มี field `depends_on` ระบุ index ของ Step ที่ต้องสำเร็จก่อนจึงเริ่มได้ Step ที่พร้อมแล้วรันพร้อมกัน
- Step ที่ล้มเหลว (หลังหมด Attempt) ทำให้ Step ที่รอมันอยู่ (ทั้งสาย) ถูก **ข้าม** ส่วน Step ในสายอื่นรันต่อจนจบ
- Workflow Run สิ้นสุดเมื่อทุก Step เป็นสำเร็จ ล้มเหลว หรือถูกข้าม ถ้ามี Step ล้มเหลวอย่างน้อยหนึ่งตัว Run ทั้งก้อนเป็น **failed**
- ผลลัพธ์ของแต่ละ Step มีสถานะ `succeeded` / `failed` / `skipped` / `running` และ API ส่ง `depends_on` กลับมาเพื่อให้ dashboard วาดผังแตกแขนงได้
- Workflow ที่มีอยู่แล้ว (ไม่มี `depends_on` เลย) ทำงานแบบเดิมทุกประการ ไม่ต้องแก้ Schedule เดิม
- dashboard: ฟอร์ม Steps เลือก "รอ step ไหน" ได้ และหน้า Workflows กับหน้ารายละเอียด Workflow Run วาดเป็นกราฟแตกแขนง

## User Stories

### กำหนด dependency
1. As an operator, I want to say which earlier Steps a Step waits for, so that I can describe branching work.
2. As an operator, I want Steps with no unfinished dependencies to start together, so that independent work runs in parallel.
3. As an operator, I want existing Schedules without `depends_on` to keep running one Step after another, so that nothing changes for what I already have.
4. As an operator, I want the API to reject a `depends_on` that points to a missing or later Step, to itself, or contains duplicates, with a clear 400, so that I cannot create a workflow that can never finish.

### การล้มเหลว
5. As an operator, I want a Step that waits on a Failed Step to be skipped, so that work depending on broken input does not run.
6. As an operator, I want Steps in other branches to keep running after one Step fails, so that one broken branch does not waste the rest of the run.
7. As an operator, I want the Workflow Run to be `failed` if any Step failed, even if other branches succeeded, so that the failure is visible in lists and on the Overview.
8. As an operator, I want a Step that waits on several Steps to start only when all of them succeeded, so that joins are safe.
9. As an operator, I want Attempt limits (`max_attempts`) to behave exactly as today inside each branch, so that retry settings keep their meaning.

### การดูผล
10. As an operator, I want each Step's result to say `succeeded`, `failed`, `skipped` or `running`, so that I can tell what happened without guessing.
11. As an operator, I want to see which Steps are running right now (several at once), so that I can follow parallel work live.
12. As an operator, I want a skipped Step to say which Step caused it, so that I can find the root failure quickly.
13. As an operator, I want Step logs to stay readable per Step even when Steps run at the same time, so that parallel runs are debuggable.
14. As an operator, I want the Workflows page and the Workflow Run detail page to draw the real branching graph, so that the picture matches how the run behaves.
15. As an operator, I want Results of runs started before this feature to render as before, so that history is not broken.

### ฟอร์ม
16. As an operator, I want to choose for each Step in the dashboard which earlier Steps it waits for, so that I do not need curl to build a branching workflow.
17. As an operator, I want the form to default a new Step to waiting for the previous one, so that the common linear case needs no extra clicks.

## Implementation Decisions

### Model
- `Step.DependsOn []int` (`json:"depends_on,omitempty"`) ใน `internal/domain/workflow/workflow.go`
- **กฎโหมดของทั้ง Workflow:** ถ้าไม่มี Step ใดมี `depends_on` เลย = โหมดเดิม (Step i รอ Step i-1) ถ้ามีอย่างน้อยหนึ่ง Step ที่มี = โหมดชัดเจน ทุก Step ใช้ `depends_on` ที่ระบุเท่านั้น และ Step ที่ไม่ระบุคือ root (เริ่มทันที) เหตุผลที่ไม่ใช้ "ว่าง = รอตัวก่อนหน้า" ต่อ Step: Go `omitempty` ทิ้ง slice ว่างตอน serialize ซ้ำ ทำให้แยก "ไม่ระบุ" ออกจาก "root" ไม่ได้ (เสี่ยงตอน Schedule ถูกอ่านแล้วเขียนกลับ)
- **dependency ชี้ได้เฉพาะ index ที่น้อยกว่า Step ตัวเอง** ลำดับใน array จึงเป็น topological order เสมอ ตรวจ cycle ไม่ต้องใช้อัลกอริทึม และ DAG ทุกแบบเขียนได้โดยเรียง Step ใหม่ ข้อแลก: ผู้ใช้ต้องเรียง Step ให้ Step ที่ถูกรออยู่ก่อนเสมอ
- `ValidateSteps` เพิ่มกฎ: index ต้องอยู่ในช่วง `0 ≤ d < i`, ไม่ซ้ำ ข้อความ error ระบุ `steps[i].depends_on`

### Execution (`internal/external/temporal/workflow.go`)
- **เลือกตัวรันจาก input (ตัดสินใจตอน implement แทน `workflow.GetVersion`):** `Execute` เป็นตัวเลือก — Workflow ที่ไม่มี `depends_on` เลย (รวม Run ทุกตัวที่เริ่มก่อนมีฟีเจอร์นี้ ซึ่ง input ใน history ไม่มี field นี้) ใช้ตัวรันสายตรงเดิมที่ไม่ถูกแตะ (`executeSequential`) ส่วนที่มี `depends_on` ใช้ตัวรันใหม่ (`executeDAG`) replay จึงปลอดภัยโดยโครงสร้าง ไม่ต้องมี marker ใน history และมี replay test จาก history จริงยืนยัน ห้ามแก้ `executeSequential` เงียบๆ
- ตัวรันใหม่: เริ่ม Step ที่ไม่มี dependency ค้าง ด้วย `workflow.Go` + future/Selector (ห้ามใช้ goroutine ปกติ) รอจน Step ใดจบ แล้วคำนวณว่า Step ใดพร้อม/ต้องข้าม วนจนทุก Step มีสถานะสุดท้าย
- Step จะ **ข้าม** เมื่อมี dependency ตัวใดตัวหนึ่งเป็น `failed` หรือ `skipped` (ลามตามสาย)
- ค่าที่ Execute คืน: slice ผลลัพธ์เรียงตาม `step_index` พร้อม error รวมถ้ามี Step ล้มเหลว (ทำให้ Temporal ตัดสิน Run เป็น failed) Step ที่ถูกข้ามไม่ก่อ error ของตัวเอง
- query handler `steps` ของตัวรันใหม่คืนทุก Step รวมที่ `pending`/`running` เพราะหลาย Step รันพร้อมกัน จึงเดาจาก "Step ที่ยังไม่มีผล" ไม่ได้อีก (ตัวรันเดิมยังคืนเฉพาะ Step ที่จบแล้ว)
- activity (`RunStep`, `K8sJobActivityName`) ไม่เปลี่ยน log ผูกกับ workflow ID + ลำดับ Step + Attempt อยู่แล้ว จึงไม่ชนกันเมื่อรันขนาน

### Result และ API
- `StepResult` เพิ่ม `status` (`pending|running|succeeded|failed|skipped` — `pending` เพิ่มจากที่ร่างแรกเพื่อให้เห็นทุก Step ตั้งแต่เริ่มรัน), `depends_on` (ว่าง = root) และสำหรับ `skipped` มี `skipped_because` (index ของ Step ที่ล้มเหลวจริงเป็นต้นเหตุ) ฟิลด์เหล่านี้มีเฉพาะผลของ Workflow ที่มี `depends_on` (ตัวรันใหม่) ผลของโหมดเดิมไม่มี และ client ตีความว่า "ไม่มี status = derive จาก error, ไม่มี depends_on = รอ Step ก่อนหน้า" (ไม่เติมค่า derive ฝั่ง backend เพื่อไม่แตะผลของตัวรันเดิม)
- ผลของ run เก่าที่ไม่มี `status`: client derive เดิม (มี `error` = failed, ไม่มี = succeeded) เก็บ logic นี้ไว้ใน dashboard
- `POST /workflow-runs` และ `POST/PUT /schedules` รับ `depends_on` ใน steps; `GET /schedules/{id}` และ `GET /workflow-runs/{id}` ส่งกลับ
- สถานะรวมของ Workflow Run ยังมาจาก Temporal เหมือนเดิม (Completed/Failed ฯลฯ) ไม่เพิ่มสถานะใหม่

### Dashboard
- `StepsEditor`: แต่ละ Step (ยกเว้น step 1) มีกล่องติ๊ก "รอ step" ของ Step ก่อนหน้าทุกตัว Step ใหม่ติ๊กตัวก่อนหน้าไว้ให้ (ข้อ 17); ถ้าผู้ใช้ไม่เคยแตะ `depends_on` เลย ส่ง request แบบโหมดเดิมไม่แนบ field
- layout ผัง: วางเป็นคอลัมน์ตาม "ชั้น" (layer = ความลึกของสายที่ยาวที่สุดจาก root) Step ชั้นเดียวกันเรียงแนวตั้ง วาดเส้นเชื่อมตาม `depends_on`
- ใช้ layout เดียวกันทั้งหน้า Workflows (`widgets/workflow-board`) และหน้ารายละเอียด Workflow Run (`entities/workflow-run`) แยกเป็นฟังก์ชัน pure ที่ทดสอบได้
- สี: succeeded เขียว, failed แดง, running เหลือง, skipped เทา (ป้าย `skipped`)
- `buildPipelineNodes` ไม่เดาอีกว่า "node สุดท้ายคือ running" ให้ใช้ `status` จาก backend

### Compatibility
- Schedule ที่สร้างไว้แล้วเก็บ steps ใน action args ของ Temporal Schedule ซึ่งไม่มี `depends_on` จึงอ่านเป็นโหมดเดิม ไม่ต้อง migrate
- worker ต้อง deploy ก่อน/พร้อม API (worker เป็นตัวรัน Execute) ลำดับ deploy ระบุในแต่ละ ticket

## Testing Decisions

- ทดสอบพฤติกรรมผ่าน seam B ที่มีอยู่ (ชุดทดสอบ workflow ด้วย Temporal test environment ดู `backend-reliability/01-prefactor-seam-a-test-harness.md`) ไม่ทดสอบรายละเอียดภายในของ scheduler
- กรณีบังคับ: (ก) 5 Step ตามผังตัวอย่างสำเร็จหมด (ข) step 1 ล้มเหลว → 3 ถูกข้าม, 2 และ 4 สำเร็จ, Run เป็น failed (ค) join: Step ที่รอสอง Step รอจนทั้งคู่สำเร็จ และถูกข้ามถ้าตัวใดล้มเหลว (ง) ไม่มี `depends_on` = พฤติกรรมเดิม (จ) Step รันขนานจริง (สอง Step เริ่มก่อนที่อีกตัวจะจบ)
- **Replay test บังคับ:** บันทึก history ของ Workflow Run แบบเดิม (ก่อนแก้) แล้ว replay ด้วยโค้ดใหม่ต้องไม่ error (ใช้ `worker.WorkflowReplayer`) นี่คือด่านป้องกันข้อเสี่ยง non-determinism
- ValidateSteps: unit test ตารางของกรณี index เสีย/ซ้ำ/ชี้ไปข้างหน้า/ชี้ตัวเอง
- Dashboard: unit test ฟังก์ชัน layout (layer) และ derive สถานะ
- Bruno: เพิ่ม request สร้าง Workflow Run แบบแตกแขนง (ล้มเหลวที่ step 1 ตามตัวอย่าง) และ 400 ของ `depends_on` ผิด ตามหลักใน `bruno/README.md`

## Out of Scope

- การรันแบบ fail-fast (หยุดทุกสายเมื่อมี Step ล้ม) และ trigger rule อื่นแบบ Airflow (`one_success`, `all_done` ฯลฯ) — Step ที่ต้อง "รันแม้ตัวก่อนล้ม" (เช่น cleanup) ยังทำไม่ได้
- เงื่อนไขแตกแขนงตามผลลัพธ์ (if/else) และการส่งข้อมูลระหว่าง Step
- จำกัดจำนวน Step ที่รันพร้อมกัน (ปัจจุบันขึ้นกับจำนวน worker และ activity slot ของ Temporal)
- ลาก-วางสร้างกราฟใน dashboard (ฟอร์มเลือก dependency แบบติ๊กเท่านั้น)
- การลองรันเฉพาะ Step ที่ล้มซ้ำ (retry from failed step)
- ข้าม Workflow (dependency ระหว่าง Schedule คนละตัว)

## Open Questions

ยืนยันแล้ว (2026-12-19 ผู้ใช้ตอบ "ตามที่เสนอ"):
1. สถานะรวมของ Run เป็น **failed** เมื่อมี Step ล้มเหลวอย่างน้อยหนึ่ง แม้สายอื่นสำเร็จ
2. `depends_on` ชี้ได้เฉพาะ Step ก่อนหน้า (index น้อยกว่า)
3. กฎโหมดของทั้ง Workflow: ไม่มี `depends_on` เลย = โหมดเดิม, มีแม้ตัวเดียว = ชัดเจนทั้งหมด

ยังเปิดอยู่ (ตรวจตอนทำ ticket 02):
4. ~~ผลต่อ Run ที่ค้างอยู่~~ **ตรวจแล้ว:** replay test (`replay_test.go`) ใช้ history จริงสองไฟล์ที่บันทึกจาก Mini PC ก่อนแก้ ผ่านกับโค้ดใหม่ และ Run เก่าเข้าตัวรันเดิมโดยโครงสร้าง
5. ~~ข้อสมมติเรื่อง test environment~~ **ตรวจแล้ว:** test environment รันสอง activity ขนานได้จริง (เทสต์ rendezvous ล้มเมื่อบังคับให้รันทีละ step) และ query `steps` คืน Step ที่ pending/running ได้

ยังไม่ได้ตรวจ: พฤติกรรมบน Temporal server จริงเมื่อมี Step รันขนาน (ต้อง deploy และรัน Bruno)

## Further Notes

- ที่มา: ผู้ใช้ขอตัวอย่างผัง 5 Step ข้างต้น และยืนยันว่าเมื่อ step 1 ล้ม step 2 และ 4 ต้องรันต่อ (2026-12-19) ก่อนหน้านี้ dashboard หน้า Workflows วาดเป็นสายตรงเพราะข้อมูลเป็นสายตรง (`widgets/workflow-board`)
- ตัวเลือกที่พิจารณาแล้วไม่ใช้: ใช้ Temporal child workflow ต่อสาย (ซับซ้อนกว่าและ history แยกจนดูผลรวมยาก) และใช้ library DAG ภายนอก (เกินความจำเป็นเมื่อ dependency ชี้ย้อนหลังเท่านั้น)
