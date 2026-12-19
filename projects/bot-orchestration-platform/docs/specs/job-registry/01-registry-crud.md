# 01: ทะเบียน Job — โมเดล, การเก็บ, CRUD API

Spec: [job-registry.md](../job-registry.md)

**What to build:** Job Definition เก็บใน PostgreSQL (และ memory เมื่อไม่มีฐานข้อมูล) พร้อม API เพิ่ม/แก้/ลบ/ดู ที่ตรวจความถูกต้องของข้อมูลครบ ยังไม่เกี่ยวกับการรัน

**Blocked by:** None (can start immediately)

**Status:** todo

- [ ] `internal/domain/jobdef` (Definition, port Repository) + กฎ validation ตาม spec (ชื่อ, queue ห้ามเป็น `bop-workflows`, key ไม่ซ้ำ ไม่เกิน 50 ช่อง, timeout/attempts ≥ 1, ชื่อไม่ชนกับ Bot ที่ฝังอยู่)
- [ ] repository แบบ memory และ PostgreSQL (migration 000005 + down) ทดสอบ jsonb round-trip
- [ ] `GET /job-definitions`, `GET /job-definitions/{name}` (404 เมื่อไม่มี), `PUT /job-definitions/{name}` (201 สร้าง / 200 แก้, 400 เมื่อไม่ถูกต้องพร้อมข้อความระบุ field), `DELETE /job-definitions/{name}` (204, 404)
- [ ] ทุก endpoint ต้องมี session (401 เมื่อไม่มี)
- [ ] เพิ่มศัพท์ Job Definition ใน GLOSSARY.md
- [ ] test แบบตาราง (usecase/HTTP) + `go test -race` + golangci-lint ผ่าน
- [ ] Bruno: CRUD ครบ, 400 ของข้อมูลผิด, 401 ไม่มี session, ชื่อชนกับ `http-status-checker`
