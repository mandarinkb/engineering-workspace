# remote-job-worker — แม่แบบ container ของ Job ภายนอก

แม่แบบ (และตัวอย่างอ้างอิง) ของ container ที่ทำงานให้ BOP: ต่อ Temporal ของ BOP, ดึงงานจากคิวของตัวเอง, รัน activity `RunStep` แล้วคืนผล และ **ลงทะเบียนตัวเองใน BOP** เพื่อให้ปรากฏใน dashboard โดยไม่ต้อง deploy BOP ใหม่ สัญญาเต็มอยู่ที่ [REMOTE-JOB-WORKER-TODO.md](../bot-orchestration-platform/REMOTE-JOB-WORKER-TODO.md) และการออกแบบทะเบียนที่ [job-registry.md](../bot-orchestration-platform/docs/specs/job-registry.md)

โมดูลนี้ไม่ import โค้ดของ BOP เลย คุยกันผ่านชื่อ activity (`RunStep`), ชื่อ task queue และ JSON ที่ตกลงกันไว้เท่านั้น ภาษาอื่นที่มี Temporal SDK ทำแบบเดียวกันได้

## เพิ่ม Job ใหม่ใน 3 ขั้น

1. **เขียนงาน:** คัดลอกโฟลเดอร์นี้เป็น repo ใหม่ แก้ `internal/jobs/jobs.go` (ฟังก์ชัน `RunStep` รับ `Step` ที่มี `bot_name` และ `config`) และแก้ `cmd/worker/definition.go` ให้ตรงกับงานจริง: คำอธิบาย, ช่อง config ที่ dashboard จะสร้างเป็นฟอร์ม, ค่าเริ่มต้นของ timeout/จำนวนครั้งที่ลอง
2. **Deploy container:** `docker build` แล้วรันบนเซิร์ฟเวอร์ใดก็ได้ที่ต่อ Temporal ของ BOP ได้ ตัวอย่างที่ [docker-compose.example.yml](docker-compose.example.yml)
3. **ใช้งาน:** ถ้าตั้ง `BOP_URL` และ `BOP_REGISTRATION_TOKEN` Job จะลงทะเบียนเองตอนเริ่มและขึ้นในหน้า Job Registry ทันที (ไม่ตั้ง = เพิ่มเองใน dashboard) จากนั้นสั่งรันครั้งเดียว ใส่เป็น Step ใน workflow หรือตั้ง Schedule ได้ผ่าน BOP ที่เดียว ไม่ต้องแตะ BOP

deploy เวอร์ชันใหม่ของ Job = build และรัน container ใหม่ ลงทะเบียนซ้ำเองด้วยข้อมูลล่าสุด (PUT แทนที่ทั้งก้อน)

## ค่าตั้ง (environment variable)

| ตัวแปร | ค่าเริ่มต้น | ความหมาย |
|---|---|---|
| `TEMPORAL_ADDRESS` | `localhost:7233` | host:port ของ Temporal ที่ BOP ใช้ |
| `TEMPORAL_NAMESPACE` | `default` | ต้อง namespace เดียวกับ BOP |
| `TASK_QUEUE` | `external-job-queue` | คิวที่ดึงงาน ต้องตรงกับ `task_queue` ที่ลงทะเบียน และห้ามเป็น `bop-workflows` |
| `BOP_URL` | (ว่าง = ไม่ลงทะเบียน) | API ของ BOP เช่น `http://bop-host:8080` |
| `BOP_REGISTRATION_TOKEN` | | token ลงทะเบียน (ตรงกับ `BOP_REGISTRATION_TOKEN` ของ bop-api อย่างน้อย 16 ตัวอักษร) จำเป็นเมื่อตั้ง `BOP_URL` |
| `JOB_NAME` | | ชื่อ Job ใน BOP (`a-z0-9` กับขีด 2-63 ตัว) คือค่า `bot_name` ที่ BOP ส่งมาใน Step จำเป็นเมื่อตั้ง `BOP_URL` |

ถ้า BOP ยังไม่ขึ้น container ลองลงทะเบียนใหม่เรื่อยๆ (รอเพิ่มทีละเท่าตัว สูงสุด 30 วินาที) โดยไม่ขัดการรับงาน ถ้า BOP ปฏิเสธ (token ผิด, ข้อมูลไม่ถูกต้อง, ชื่อชนกับ Bot ที่ฝังอยู่) จะ log ข้อความของ BOP แล้ว worker ทำงานต่อ ต้องแก้ค่าตั้งแล้ว deploy ใหม่

## สัญญากับ BOP (สรุป)

- ลงทะเบียน activity ชื่อ **`RunStep`** บนคิวของตัวเอง รับ JSON ของ Step (`bot_name`, `config`, `timeout_seconds` ...) คืนข้อความสรุปเป็น string
- ผิดพลาดที่ลองใหม่ไม่หาย (config ผิด) คืน `temporal.NewApplicationError(..., "ConfigError", ...)` เพื่อไม่ให้ลองซ้ำ error อื่นลองซ้ำตามจำนวนครั้งของ Step
- งานยาวต้องส่ง heartbeat (`activity.RecordHeartbeat`) และเลิกทำเมื่อ `ctx` ถูกยกเลิก
- **ห้ามใส่ความลับใน `config`:** ค่านี้ถูกเก็บใน Temporal history แบบอ่านได้ ให้ Job อ่านความลับจาก environment ของ container ตัวเอง

## เครือข่าย

worker ต่อ **ออก** ไปหา Temporal (`TEMPORAL_ADDRESS`) และ BOP (`BOP_URL`) เท่านั้น ไม่ต้องเปิดพอร์ตรับเข้าที่เซิร์ฟเวอร์ของ Job แต่ Temporal ไม่มีการยืนยันตัวตนในตัว: อย่าเปิดพอร์ต 7233 สู่เครือข่ายกว้าง ใช้ VPN (เช่น WireGuard), firewall จำกัด IP ของเซิร์ฟเวอร์ Job หรือ mTLS ของ Temporal (ตอนนี้ Temporal บน Mini PC ผูกกับ `127.0.0.1` โดยตั้งใจ ต้องเลือกวิธีเปิดก่อนใช้ข้ามเครื่อง)

## jobcode ตัวอย่างในแม่แบบ

| jobcode | พฤติกรรม | สาธิต |
|---|---|---|
| `PING` | ตอบ `pong` ทันที | smoke test |
| `LONG_TASK` | ทำงาน 10 วินาที ส่ง heartbeat ทุก 2 วินาที | heartbeat และการยกเลิก |
| `FAIL_TRANSIENT` | error ธรรมดา (ลองซ้ำได้) | retry |
| ว่าง/ไม่รู้จัก | `ConfigError` (ไม่ลองซ้ำ) | config ผิด |

## พัฒนาและทดสอบ

```bash
go test -race ./...
# ต้องมี Temporal รันอยู่ (docker-compose.yml ของ projects/bot-orchestration-platform)
go run ./cmd/worker                       # ไม่ลงทะเบียน (ไม่ตั้ง BOP_URL) ดึงคิว external-job-queue
BOP_URL=http://localhost:8080 BOP_REGISTRATION_TOKEN=... JOB_NAME=example-jobs TASK_QUEUE=example-jobs-queue go run ./cmd/worker
```

สั่งรันผ่าน BOP: `POST /job-definitions/example-jobs/runs` ด้วย `{"config": {"jobcode": "PING"}}` (ต้องมี session ตามปกติ)
