package temporal

import (
	"time"

	"go.temporal.io/sdk/workflow"

	wfdomain "bop/internal/domain/workflow"
)

// startStepActivity สั่ง activity ของ Step หนึ่งโดยไม่รอผล คืน Future ให้ผู้เรียกรอเอง — ตั้ง
// ActivityOptions เหมือนตัวรันสายตรงทุกอย่าง (timeout ต่อ step, task queue, RetryPolicy) และส่ง
// argument ชุดเดียวกัน (Step หรือ K8sJobSpec + ลำดับ Step) เพื่อให้ log ผูกกับ workflow ID +
// ลำดับ Step + Attempt ได้เหมือนเดิม และ Step ที่รันขนานกันไม่ชนกันเพราะ index ต่างกัน
func startStepActivity(ctx workflow.Context, step wfdomain.Step, index int) workflow.Future {
	timeout := defaultActivityTimeout
	if step.TimeoutSeconds > 0 {
		timeout = time.Duration(step.TimeoutSeconds) * time.Second
	}
	stepCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: timeout,
		TaskQueue:           step.TaskQueue,
		RetryPolicy:         stepRetryPolicy(step),
	})
	if step.K8sJob != nil {
		return workflow.ExecuteActivity(stepCtx, K8sJobActivityName, *step.K8sJob, index)
	}
	return workflow.ExecuteActivity(stepCtx, ActivityName, step, index)
}

// executeDAG คือตัวรันของ Workflow ที่มี depends_on (ดู docs/specs/step-dependencies.md):
//   - Step เริ่มได้เมื่อทุก Step ที่มันรอสำเร็จ Step ที่พร้อมพร้อมกันถูกสั่งรันพร้อมกัน
//   - Step ที่รอ Step ล้มเหลวหรือถูกข้าม จะ "ถูกข้าม" (ลามตามสาย) ไม่ถูกรัน
//   - Step ในสายอื่นรันต่อจนจบ ไม่ถูกหยุดเพราะสายอื่นล้ม
//   - จบเมื่อทุก Step มีสถานะสุดท้าย ถ้ามี Step ล้มเหลวอย่างน้อยหนึ่งตัว คืน error (Run เป็น failed)
//
// ต้อง deterministic เหมือนทุก workflow function: ใช้เฉพาะ Selector/Future ของ SDK และวนตาม index
// จากน้อยไปมากเสมอ (ห้ามวน map) ผลลัพธ์ทุกครั้งที่ replay จึงสั่ง command ลำดับเดิม
func executeDAG(ctx workflow.Context, wf wfdomain.Workflow) ([]wfdomain.StepResult, error) {
	deps := wfdomain.ResolveDependencies(wf.Steps)

	results := make([]wfdomain.StepResult, len(wf.Steps))
	for i, step := range wf.Steps {
		results[i] = wfdomain.StepResult{
			StepIndex: i,
			BotName:   step.BotName,
			Status:    wfdomain.StatusPending,
			DependsOn: deps[i],
		}
	}
	stepErrs := make([]error, len(wf.Steps))

	// query handler อ่านอย่างเดียว คืนทุก Step รวมที่ pending/running เพื่อให้ client รู้โครงสร้าง
	// ทั้งผังและวาดสถานะระหว่างรันได้ (ตัวรันสายตรงเดิมคืนเฉพาะ Step ที่จบแล้ว)
	err := workflow.SetQueryHandler(ctx, "steps", func() ([]wfdomain.StepResult, error) {
		return results, nil
	})
	if err != nil {
		return nil, err
	}

	selector := workflow.NewSelector(ctx)
	running := 0

	// settle วนจนไม่มีอะไรเปลี่ยนอีก: ข้าม Step ที่ dependency ตัวใดตัวหนึ่งล้ม/ถูกข้าม แล้วสั่งรัน
	// Step ที่ dependency สำเร็จครบ — ข้ามต้องทำก่อนสั่งรันในรอบเดียวกัน และต้องวนซ้ำเพราะการข้าม
	// Step หนึ่งอาจทำให้ Step ถัดไปในสายถูกข้ามต่อ (index ชี้ย้อนหลังเท่านั้น วนครั้งเดียวตาม
	// index ก็ลามครบ แต่ Step ที่ถูกปล่อยรันต้องเห็นสถานะล่าสุดของ dependency เสมอ)
	settle := func() {
		for i := range wf.Steps {
			if results[i].Status != wfdomain.StatusPending {
				continue
			}
			blocked := false
			ready := true
			for _, d := range deps[i] {
				switch results[d].Status {
				case wfdomain.StatusFailed:
					cause := d
					results[i].Status = wfdomain.StatusSkipped
					results[i].SkippedBecause = &cause
					blocked = true
				case wfdomain.StatusSkipped:
					cause := *results[d].SkippedBecause
					results[i].Status = wfdomain.StatusSkipped
					results[i].SkippedBecause = &cause
					blocked = true
				case wfdomain.StatusSucceeded:
				default: // pending หรือ running
					ready = false
				}
				if blocked {
					break
				}
			}
			if blocked || !ready {
				continue
			}

			index := i
			results[index].Status = wfdomain.StatusRunning
			running++
			selector.AddFuture(startStepActivity(ctx, wf.Steps[index], index), func(f workflow.Future) {
				running--
				var summary string
				if err := f.Get(ctx, &summary); err != nil {
					results[index].Status = wfdomain.StatusFailed
					results[index].Error = err.Error()
					stepErrs[index] = err
					return
				}
				results[index].Status = wfdomain.StatusSucceeded
				results[index].Summary = summary
			})
		}
	}

	for {
		settle()
		if running == 0 {
			break
		}
		selector.Select(ctx)
	}

	for i := range stepErrs {
		if stepErrs[i] != nil {
			return results, stepErrs[i]
		}
	}
	return results, nil
}
