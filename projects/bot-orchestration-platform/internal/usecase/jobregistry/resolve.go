package jobregistry

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"bop/internal/domain/apperr"
	"bop/internal/domain/workflow"
)

// ResolveSteps แปลง Step ที่อ้างถึง Job ในทะเบียนให้พร้อมรัน (docs/specs/job-registry.md หัวข้อ resolution):
//   - Step ที่ระบุ task_queue หรือ k8s_job เอง ผ่านไปเหมือนเดิมทุกประการ (ไม่ค้นทะเบียนเลย)
//   - Step ของ Bot ที่ฝังอยู่ใน BOP ผ่านไปเหมือนเดิม
//   - Step ของ Job ในทะเบียน: เติม task_queue ของ Job, เติม timeout/max_attempts ด้วยค่าเริ่มต้นเมื่อ Step ไม่ได้ตั้งเอง
//     และตรวจว่ามีช่อง config บังคับครบ (key ที่อยู่นอก schema ปล่อยผ่าน)
//   - ชื่อที่ไม่ใช่อะไรเลย: apperr.ErrInvalid (ดีกว่าปล่อยให้ Run ค้างหรือล้มตอนรัน)
//
// คืนสำเร็จเป็นสำเนาใหม่ ไม่แก้ slice ที่รับมา ค่าที่ได้ถูก "ถ่ายภาพ" ไว้ใน Step — แก้ทะเบียนทีหลังไม่เปลี่ยน
// Schedule ที่สร้างไปแล้ว จนกว่าจะบันทึก Schedule นั้นใหม่
func (s *Service) ResolveSteps(ctx context.Context, steps []workflow.Step) ([]workflow.Step, error) {
	builtins := s.builtins()
	out := make([]workflow.Step, len(steps))
	for i, st := range steps {
		st = st.Clone()
		out[i] = st
		if st.TaskQueue != "" || st.K8sJob != nil || slices.Contains(builtins, st.BotName) {
			continue
		}
		if st.BotName == "" {
			return nil, apperr.Invalid(fmt.Sprintf("steps[%d].bot_name is required", i))
		}
		def, err := s.repo.Get(ctx, st.BotName)
		if errors.Is(err, apperr.ErrNotFound) {
			return nil, apperr.Invalid(fmt.Sprintf("steps[%d]: unknown job %q (not a built-in bot and not in the job registry)", i, st.BotName))
		}
		if err != nil {
			return nil, err
		}
		for _, f := range def.ConfigSchema {
			if f.Required && st.Config[f.Key] == "" {
				return nil, apperr.Invalid(fmt.Sprintf("steps[%d] (job %q): missing required config %q", i, def.Name, f.Key))
			}
		}
		st.TaskQueue = def.TaskQueue
		if st.TimeoutSeconds == 0 && def.DefaultTimeoutSeconds != nil {
			st.TimeoutSeconds = *def.DefaultTimeoutSeconds
		}
		if st.MaxAttempts == nil && def.DefaultMaxAttempts != nil {
			n := *def.DefaultMaxAttempts
			st.MaxAttempts = &n
		}
		out[i] = st
	}
	return out, nil
}
