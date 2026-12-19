// Command worker คือแม่แบบ container ของ Job ภายนอกที่ BOP สั่งงานผ่าน Temporal: ต่อ Temporal เดียวกับ BOP, ดึงงานจากคิว
// ของตัวเอง (TASK_QUEUE) แล้วรัน activity "RunStep" ตามสัญญาใน projects/bot-orchestration-platform/REMOTE-JOB-WORKER-TODO.md
// และ (ถ้าตั้ง BOP_URL) ลงทะเบียน Job ตัวเองใน BOP ให้ปรากฏใน dashboard โดยไม่ต้อง deploy BOP ใหม่
//
// ทั้งหมดตั้งค่าผ่าน environment variable ดู internal/config และ README.md — image เดียวใช้ได้ทุกเซิร์ฟเวอร์
// กระบวนการนี้ไม่ import โค้ดของ BOP เลย (คุยกันผ่านชื่อ activity, task queue และ JSON ที่ตกลงกันไว้เท่านั้น)
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"remote-job-worker/internal/config"
	"remote-job-worker/internal/jobs"
	"remote-job-worker/internal/registration"
)

// activityName ต้องตรงกับ workflow.ActivityName ของ BOP ("RunStep") เป๊ะ — Temporal จับคู่ด้วยชื่อ
const activityName = "RunStep"

func main() {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	c, err := client.Dial(client.Options{HostPort: cfg.TemporalAddress, Namespace: cfg.Namespace})
	if err != nil {
		log.Fatalf("connect to temporal: %v", err)
	}
	defer c.Close()

	w := worker.New(c, cfg.TaskQueue, worker.Options{})
	w.RegisterActivityWithOptions(jobs.RunStep, activity.RegisterOptions{Name: activityName})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if cfg.RegistrationEnabled() {
		// ลงทะเบียนเป็นงานเบื้องหลัง: BOP ยังไม่ขึ้นก็ลองใหม่เรื่อยๆ โดยไม่บล็อกการรับงาน (ถ้า BOP ปฏิเสธข้อมูล/token
		// คือค่าตั้งผิด log ไว้ชัดๆ แล้วปล่อยให้ worker ทำงานต่อ เพิ่ม Job มือใน dashboard ได้)
		go func() {
			err := registration.RegisterWithRetry(ctx, cfg.BopURL, cfg.RegistrationToken, cfg.JobName, definition(cfg.TaskQueue))
			switch {
			case err == nil:
				log.Printf("registered job %q (queue %q) in BOP", cfg.JobName, cfg.TaskQueue)
			case errors.Is(err, context.Canceled):
			default:
				log.Printf("could not register job %q in BOP: %v (the worker keeps running; fix the settings and redeploy, or add the job in the dashboard)", cfg.JobName, err)
			}
		}()
	} else {
		log.Print("BOP_URL not set: not registering with BOP, add this job in the dashboard yourself")
	}

	log.Printf("job worker listening on task queue %q (temporal %s, namespace %q)", cfg.TaskQueue, cfg.TemporalAddress, cfg.Namespace)
	if err := w.Run(worker.InterruptCh()); err != nil {
		log.Fatalf("worker stopped with error: %v", err)
	}
}
