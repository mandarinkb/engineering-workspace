package main

import (
	"testing"

	"remote-job-worker/internal/jobs"
)

// TestDefinition_DeclaresEveryConfigKeyTheJobReads กันไม่ให้ schema ที่ลงทะเบียนกับโค้ดของ Job เพี้ยนจากกัน: ช่อง
// jobcode ที่ลงทะเบียนต้องเป็นช่องบังคับ และงานที่ใช้ชื่อนั้นต้องรันได้จริง
func TestDefinition_DeclaresEveryConfigKeyTheJobReads(t *testing.T) {
	d := definition("report-queue")
	if d.TaskQueue != "report-queue" {
		t.Errorf("task queue = %q", d.TaskQueue)
	}
	if len(d.ConfigSchema) != 1 || d.ConfigSchema[0].Key != "jobcode" || !d.ConfigSchema[0].Required || d.ConfigSchema[0].Type != "text" {
		t.Fatalf("schema = %+v, want one required text field named jobcode", d.ConfigSchema)
	}
	out, err := jobs.RunStep(t.Context(), jobs.Step{BotName: "example", Config: map[string]string{d.ConfigSchema[0].Key: "PING"}})
	if err != nil || out != "pong" {
		t.Errorf("RunStep with the declared key = (%q, %v), want pong", out, err)
	}
}
