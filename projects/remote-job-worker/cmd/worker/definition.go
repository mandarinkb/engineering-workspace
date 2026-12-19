package main

import "remote-job-worker/internal/registration"

// definition คือ "ใบสมัคร" ของ Job นี้ที่ลงทะเบียนใน BOP ตอนเริ่ม — **แก้ตรงนี้เมื่อทำ Job ของจริง**: คำอธิบาย, ช่อง config
// ที่ dashboard จะสร้างเป็นฟอร์มให้ผู้สั่งรันกรอก (ชื่อ key ต้องตรงกับที่ jobs.RunStep อ่านจาก step.Config), และค่าเริ่มต้น
// ของ timeout / จำนวนครั้งที่ลอง ค่าใน config ถูกเก็บใน Temporal history แบบอ่านได้ ห้ามใส่ความลับ
// ให้ Job อ่านความลับจาก environment ของ container ตัวเอง
func definition(taskQueue string) registration.Payload {
	timeout, attempts := 60, 3
	return registration.Payload{
		Description: "ตัวอย่าง: เลือก jobcode PING (ตอบ pong), LONG_TASK (ทำงาน 10 วินาทีพร้อม heartbeat) หรือ FAIL_TRANSIENT (ล้มเหลวชั่วคราว)",
		TaskQueue:   taskQueue,
		ConfigSchema: []registration.ConfigField{
			{Key: "jobcode", Label: "Job Code (PING, LONG_TASK หรือ FAIL_TRANSIENT)", Type: "text", Required: true},
		},
		DefaultTimeoutSeconds: &timeout,
		DefaultMaxAttempts:    &attempts,
	}
}
