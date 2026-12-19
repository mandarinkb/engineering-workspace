# เลิกใช้ Bot external-job: BOP ไม่รันงานภายนอกในเครื่องเดียวกับตัวเอง

Bot `external-job` shell out ไปเรียก Go binary ภายนอกที่ path คงที่ (`/opt/bop/bin/external-job-runner`) ด้วย `--jobcode=<รหัส>` ในเครื่อง/container เดียวกับ `bop-api` และ `bop-worker` เราลบ Bot นี้ออก

## เหตุผล

- เจตนาของระบบคือ BOP เป็น **ตัวกลางตัวเดียวที่ deploy ไม่บ่อย** ส่วนงานแต่ละตัวถูก deploy แยก (คนละ container, คนละเซิร์ฟเวอร์, ภาษาใดก็ได้) การให้งานมารันที่เดียวกับ BOP ขัดกับเจตนานี้ เพราะต้อง copy binary เข้า image ของ BOP และ deploy BOP ใหม่ทุกครั้งที่งานเปลี่ยน
- ใน image จริงของ `bop-worker` (`distroless/static`) ไม่มี binary ตัวนั้นและไม่มี shell อยู่แล้ว path ยังเป็น placeholder จึงไม่เคยถูกใช้งานจริง ข้อมูลบน Mini PC ไม่มี Job หรือ Schedule ที่ใช้ Bot นี้
- รองรับ arg ได้เฉพาะรูปแบบ `--jobcode=` และไม่รองรับ quote ในอาร์กิวเมนต์

## ผลที่ตามมา

- งานภายนอกใช้ **remote Temporal worker** (`Step.TaskQueue`) หรือ **Kubernetes Job** (`Step.K8sJob`) แทน ดู README หัวข้อ "งานภายนอก" ทิศทางถัดไปคือทะเบียน Job แบบ dynamic ให้เพิ่มงานโดยไม่ต้อง deploy BOP ดู `docs/specs/job-registry.md`
- ลบโค้ด `internal/external/bots/externaljob/` และการ register ใน `cmd/bop`, `cmd/bop-worker` โค้ดเดิมเก็บที่ git tag `archive/external-job-bot`
- Bot ที่เหลือใน BOP มีตัวเดียวคือ `http-status-checker` (ตัวอย่างและเครื่องมือเช็คสถานะ)
- เอกสารเดิม `EXTERNAL-JOB-BOT-TODO.md` เก็บไว้เป็นประวัติ ใส่ป้ายว่าเลิกใช้
