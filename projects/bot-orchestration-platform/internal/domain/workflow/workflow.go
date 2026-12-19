// Package workflow ให้ definition ของ Workflow ที่ BOP รองรับ: ลำดับของ Step (สั่งรัน
// bot ทีละตัวตามลำดับ, step ถัดไปเริ่มได้ก็ต่อเมื่อ step ก่อนหน้าสำเร็จ) — ตัว "engine"
// ที่รัน Workflow นี้จริงๆ คือ Temporal (ดู internal/external/temporal/workflow.go: Execute คือ Temporal workflow
// function, internal/external/temporal/activity.go: Activities.RunStep คือ Temporal Activity ที่เรียก bot.Run จริง)
//
// เดิม package นี้เขียน execution engine เองทั้งหมด (Runner.Trigger รันแบบ synchronous
// ผ่าน worker.Pool.SubmitAndWait, RunRepository เก็บผลแบบ in-memory) ก่อนย้ายมาใช้
// Temporal จริงจังตาม FULLSTACK-INFRA-ROADMAP.md Phase 2.5 — ดูเหตุผลและ Open Question
// ที่ตัดสินใจไว้ที่ TEMPORAL-MIGRATION-TODO.md ที่ root ของโปรเจกต์นี้ Step/Workflow
// (type ด้านล่าง) เป็นส่วนเดียวที่เก็บไว้ต่อจากเวอร์ชันเดิม ใช้เป็น "input schema" ให้
// Execute อ่านแทนที่จะออกแบบ type ใหม่ทั้งหมด (Open Question ข้อ 1 ในเอกสารนั้น)
package workflow

import (
	"fmt"
	"maps"
	"slices"

	"bop/internal/domain/bot"
)

// Step คือขั้นตอนหนึ่งใน workflow — สั่งรัน bot ตัวหนึ่งด้วย config ที่กำหนด — json tag
// เป็น snake_case เพราะตอนนี้ type นี้ถูกใช้เป็น request/response body ตรงๆ ของ
// POST /schedules (ดู internal/adapter/http/create_schedule.go) ไม่ใช่แค่ argument ภายใน
// ที่ส่งผ่าน Temporal payload เหมือนเดิมอย่างเดียวแล้ว
type Step struct {
	BotName string     `json:"bot_name"`
	Config  bot.Config `json:"config"`
	// TimeoutSeconds คือ StartToCloseTimeout เฉพาะของ step นี้ (หน่วยวินาที) — ถ้าเป็น 0
	// (ไม่ได้ระบุมา) Execute (internal/external/temporal/workflow.go) จะใช้ defaultActivityTimeout กลางแทน เพิ่ม field
	// นี้ด้วยเหตุผลเดียวกับ job.Job.TimeoutSeconds: bot บางตัว (เช่น externaljob) ใช้เวลา
	// ทำงานนานกว่า 30 วินาทีที่เป็นค่าเริ่มต้นของทั้งระบบมาก ต้องกำหนดได้ต่อ step แทนที่จะ
	// บังคับใช้ค่าเดียวกันทุก step ในทุก workflow (ดู EXTERNAL-JOB-BOT-TODO.md)
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
	// MaxAttempts คือจำนวน Attempt สูงสุดของ step นี้ (≥ 1) ก่อนจะกลายเป็น Failed Step — nil
	// (ไม่ได้ระบุมา) Execute (internal/external/temporal/workflow.go) ใช้ค่าเริ่มต้น 3 แทน เป็น
	// pointer ไม่ใช่ int เฉยๆ เพราะต้องแยก "ไม่ส่งมา" ออกจาก "ส่ง 0 มา" ซึ่งเป็นค่าที่ไม่ถูกต้อง
	// และต้องตอบ 400 (ดู ValidateSteps)
	MaxAttempts *int `json:"max_attempts,omitempty"`
	// DependsOn คือ index (ในลิสต์ steps) ของ Step ที่ต้องสำเร็จก่อน Step นี้จึงเริ่มได้ ชี้ได้เฉพาะ
	// Step ก่อนหน้า (index น้อยกว่าของตัวเอง) ลำดับในลิสต์จึงเป็น topological order เสมอ
	// กฎของทั้ง Workflow (ดู ResolveDependencies): ไม่มี Step ใดระบุ depends_on เลย = โหมดเดิม
	// (แต่ละ Step รอ Step ก่อนหน้า) ถ้ามีอย่างน้อยหนึ่ง Step ระบุ = โหมดชัดเจน ทุก Step ใช้เฉพาะ
	// depends_on ที่ระบุ และ Step ที่ไม่ระบุคือ root (เริ่มทันที) ไม่ใช้ "ว่าง = รอตัวก่อนหน้า" ต่อ Step
	// เพราะ omitempty ทิ้ง slice ว่างตอน serialize จึงแยก "ไม่ระบุ" ออกจาก "root" ไม่ได้
	// (ดู docs/specs/step-dependencies.md)
	DependsOn []int `json:"depends_on,omitempty"`
	// TaskQueue คือชื่อ Temporal Task Queue ที่ Activity ของ step นี้จะถูกส่งไปให้รัน — ถ้า
	// เป็นค่าว่าง (ไม่ได้ระบุมา) ใช้ task queue เดียวกับตัว workflow เอง (TaskQueueName คงที่
	// "bop-workflows") ซึ่งมีแค่ cmd/bop-worker เป็นคน poll อยู่ ทำให้ Activities.RunStep
	// (internal/external/temporal/activity.go) เป็นคนรับงานไปหา bot.Bot จาก local registry ตามปกติ (พฤติกรรมเดิมก่อน
	// เพิ่ม field นี้ ไม่มีอะไรเปลี่ยน)
	//
	// ถ้าระบุ TaskQueue เป็นชื่ออื่น: Temporal จะส่ง Activity call ไปยัง worker process
	// ที่ poll task queue ชื่อนั้นแทน — worker นั้นไม่จำเป็นต้องเป็น cmd/bop-worker เลยด้วยซ้ำ
	// (อยู่คนละ repo/binary/แม้แต่คนละภาษาก็ได้ ขอแค่ register activity function ภายใต้ชื่อ
	// "RunStep" ตรงกับ ActivityName ด้านล่างเป๊ะ และรับ/คืนค่าที่ serialize เข้ากันได้กับ
	// Step/string ผ่าน JSON default DataConverter ของ Temporal) — ใช้กรณี job/bot อยู่คนละ
	// repository และ deploy คนละจังหวะกับ BOP จริงๆ จนไม่คุ้มทำเป็น bot.Bot ภายใน BOP เอง
	// (ดู REMOTE-JOB-WORKER-TODO.md สำหรับ contract เต็มที่ remote worker ต้อง implement)
	TaskQueue string `json:"task_queue,omitempty"`
	// K8sJob ไม่เป็น nil หมายความว่า step นี้ไม่รันผ่าน bot.Bot registry หรือ remote task
	// queue เลย แต่ให้ Temporal Activity ของ cmd/bop-worker เองเป็นคนสั่งสร้าง Kubernetes
	// Job (ephemeral container) ต่อการรันหนึ่งครั้ง แล้วรอดูผล — เป็นทางเลือกที่สาม (คู่กับ
	// TaskQueue ด้านบน) สำหรับ job ที่อยากรันด้วย container image อะไรก็ได้โดยไม่ต้อง embed
	// Temporal SDK เข้าไปในโค้ดของ job เองเลยด้วยซ้ำ (ต่างจาก remote worker ที่ต้อง embed
	// SDK) แลกกับ cold-start latency ที่สูงกว่า (ต้อง schedule pod + pull image ทุกครั้ง) —
	// ดู K8S-JOB-HYBRID-EXECUTION-TODO.md สำหรับ design doc เต็มๆ และตารางเทียบ 3 ทางเลือก
	//
	// BotName/Config/TaskQueue ด้านบนจะถูกละเว้นทั้งหมดถ้า K8sJob ไม่ nil (K8sJob เป็นคน
	// กำหนดว่าจะรันอะไรแทน) — ห้ามตั้งทั้ง TaskQueue และ K8sJob พร้อมกันในกรณีปกติ (ยังไม่มี
	// error validation ตรงนี้ ปล่อยเป็น TODO ของตอน implement จริง)
	K8sJob *K8sJobSpec `json:"k8s_job,omitempty"`
}

// K8sJobSpec คือ input ของ Kubernetes Job hybrid execution (ดู Step.K8sJob ด้านบน) —
// เทียบเท่า bot.Config ของ bot.Bot ปกติ แต่เป็น field ตายตัวแทนที่จะเป็น map[string]string
// เพราะค่าพวกนี้ (image, command, args) เป็น "รูปร่างของ container ที่จะรัน" ไม่ใช่ค่า
// config อิสระที่ bot แต่ละตัวกำหนดเอง
type K8sJobSpec struct {
	// Image คือ container image ที่จะรัน (required — ไม่มี default เพราะไม่มี image
	// ทั่วไปที่ใช้ได้กับทุกงาน) เช่น "registry.example.com/report-job:v1.2.3"
	Image string `json:"image"`
	// Command override entrypoint ของ image (ไม่บังคับ — ถ้าไม่ระบุใช้ ENTRYPOINT เดิมของ
	// image นั้น)
	Command []string `json:"command,omitempty"`
	// Args คือ argument ที่ส่งต่อให้ container (เช่น jobcode flag คล้าย externaljob)
	Args []string `json:"args,omitempty"`
	// Env คือ environment variable เพิ่มเติมที่ set ให้ container
	Env map[string]string `json:"env,omitempty"`
	// Namespace คือ K8s namespace ที่จะสร้าง Job — ถ้าเป็นค่าว่าง ใช้ default namespace ที่
	// JobActivities ถูก config ไว้ตอน wiring ใน cmd/bop-worker/main.go (ไม่ hardcode
	// namespace ไว้ในนี้ตรงๆ เพราะอยากให้ต่าง environment (dev/staging/prod) ตั้งค่า
	// namespace default ต่างกันได้โดยไม่ต้องแก้ workflow.Step ทุกจุดที่เรียกใช้)
	Namespace string `json:"namespace,omitempty"`
}

// Clone คืนสำเนาแบบลึกของ step: Config, K8sJob และ slice/map ข้างใน K8sJob ถูกคัดลอกใหม่
// ทั้งหมด ผู้ถือสำเนาแก้ค่าได้โดยไม่กระทบต้นฉบับ
func (s Step) Clone() Step {
	s.Config = maps.Clone(s.Config)
	if s.MaxAttempts != nil {
		n := *s.MaxAttempts
		s.MaxAttempts = &n
	}
	s.DependsOn = slices.Clone(s.DependsOn)
	if s.K8sJob != nil {
		k := *s.K8sJob
		k.Command = slices.Clone(k.Command)
		k.Args = slices.Clone(k.Args)
		k.Env = maps.Clone(k.Env)
		s.K8sJob = &k
	}
	return s
}

// ValidateSteps ตรวจค่าต่อ Step ที่ client ส่งมา ใช้ร่วมกันทั้ง Schedule และ ad-hoc Workflow Run
// เพื่อให้กฎเดียวกันทั้งสองทาง — ตรวจ max_attempts (ถ้าส่งมาต้อง ≥ 1) เพราะ 0 หรือติดลบจะถูก
// Temporal ตีความเป็น "ลองใหม่ไม่จำกัด" ซึ่งคือปัญหาที่ field นี้มาแก้พอดี และตรวจ depends_on:
// แต่ละ index ต้องอยู่ในช่วง 0 ≤ d < i (ชี้ได้เฉพาะ Step ก่อนหน้า จึงไม่มีวนลูป) และไม่ซ้ำกัน
func ValidateSteps(steps []Step) error {
	for i, s := range steps {
		if s.MaxAttempts != nil && *s.MaxAttempts < 1 {
			return fmt.Errorf("steps[%d].max_attempts ต้องมากกว่าหรือเท่ากับ 1", i)
		}
		seen := make(map[int]bool, len(s.DependsOn))
		for _, d := range s.DependsOn {
			if i == 0 {
				return fmt.Errorf("steps[0].depends_on ต้องว่าง เพราะ Step แรกไม่มี Step ก่อนหน้าให้รอ")
			}
			if d < 0 || d >= i {
				return fmt.Errorf("steps[%d].depends_on มี index %d ที่ไม่ถูกต้อง ต้องชี้ Step ก่อนหน้า (0 ถึง %d)", i, d, i-1)
			}
			if seen[d] {
				return fmt.Errorf("steps[%d].depends_on มี index %d ซ้ำ", i, d)
			}
			seen[d] = true
		}
	}
	return nil
}

// ResolveDependencies คืน dependency ของแต่ละ Step (index ของ Step ที่ต้องรอ) ตามกฎของทั้ง
// Workflow: ไม่มี Step ใดระบุ depends_on = โหมดเดิม (Step i รอ Step i-1, Step 0 ไม่รอใคร)
// มิฉะนั้นใช้ depends_on ตามที่ระบุเท่านั้น (Step ที่ไม่ระบุคือ root) ใช้ร่วมกันทั้งตัวรัน
// workflow และตัวสร้างผลลัพธ์ เพื่อให้ตีความตรงกันทุกที่ — รับลิสต์ที่ผ่าน ValidateSteps แล้ว
func ResolveDependencies(steps []Step) [][]int {
	deps := make([][]int, len(steps))
	explicit := HasExplicitDependencies(steps)
	for i, s := range steps {
		switch {
		case explicit:
			if len(s.DependsOn) > 0 {
				deps[i] = slices.Clone(s.DependsOn)
			}
		case i > 0:
			deps[i] = []int{i - 1}
		}
	}
	return deps
}

// Workflow คือลำดับของ Step ที่ต้องรันเรียงกันตามลำดับ (step แรกสุดในลิสต์รันก่อนเสมอ)
// — Name ถูกใช้เป็นส่วนหนึ่งของ Temporal Workflow ID ตอนสร้าง Schedule (ดู
// cmd/bop-worker/main.go, internal/usecase/schedule) เพื่อให้เปิด Temporal
// UI แล้วรู้ทันทีว่า run ไหนเป็นของ workflow ที่ชื่ออะไร
type Workflow struct {
	Name  string `json:"name"`
	Steps []Step `json:"steps"`
}

// StepResult คือผลลัพธ์ของ step หนึ่งที่รันไปแล้ว เก็บไว้ใน slice ที่ Execute คืนกลับและ
// เปิดให้ query ผ่าน Temporal Query handler "steps" (ดู internal/external/temporal/workflow.go) — ต่างจากเวอร์ชันก่อน
// Temporal ตรงที่ไม่มี JobID ผูกกับ job.Repository อีกต่อไป เพราะ job.Repository ตอนนี้
// เก็บไว้เฉพาะ job เดี่ยวๆ ที่สั่งตรงผ่าน POST /bots/{name}/jobs เท่านั้น (Open Question
// ข้อ 3 ใน TEMPORAL-MIGRATION-TODO.md — ดูหมายเหตุเรื่อง log ID ใน internal/external/temporal/activity.go ประกอบ)
type StepResult struct {
	StepIndex int    `json:"step_index"`
	BotName   string `json:"bot_name"`
	Summary   string `json:"summary,omitempty"` // มีค่าก็ต่อเมื่อ step นี้สำเร็จ
	Error     string `json:"error,omitempty"`   // มีค่าก็ต่อเมื่อ step นี้ล้มเหลว

	// ฟิลด์ข้างล่างนี้มีเฉพาะผลของ Workflow ที่มี depends_on (โหมดชัดเจน ดู
	// docs/specs/step-dependencies.md) — ผลของโหมดเดิม (สายตรง) ไม่มี และ client ต้องตีความว่า
	// "ไม่มี status = derive จาก error" และ "ไม่มี depends_on = รอ Step ก่อนหน้า"
	//
	// Status คือสถานะของ Step: pending (ยังไม่ถึงคิว), running, succeeded, failed, skipped
	Status string `json:"status,omitempty"`
	// DependsOn คือ index ของ Step ที่ Step นี้รอ (ว่าง = root)
	DependsOn []int `json:"depends_on,omitempty"`
	// SkippedBecause คือ index ของ Step ที่ล้มเหลวจริงอันเป็นต้นเหตุ (มีเฉพาะ status skipped) ชี้ไปที่
	// Step ที่ failed เสมอ ไม่ใช่ Step ที่ถูกข้ามด้วยกัน
	SkippedBecause *int `json:"skipped_because,omitempty"`
}

// ค่าที่เป็นไปได้ของ StepResult.Status
const (
	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusSkipped   = "skipped"
)

// HasExplicitDependencies บอกว่า Workflow นี้อยู่ในโหมดชัดเจนหรือไม่ (มีอย่างน้อยหนึ่ง Step ระบุ
// depends_on) — Execute ใช้เลือกตัวรัน: โหมดเดิมใช้ตัวรันสายตรงเดิมทุกประการ จึง replay history
// ของ Run ที่เริ่มก่อนมีฟีเจอร์นี้ได้โดยไม่ต้องมี marker ใน history (Run เก่าไม่มี depends_on ใน input)
func HasExplicitDependencies(steps []Step) bool {
	for _, s := range steps {
		if len(s.DependsOn) > 0 {
			return true
		}
	}
	return false
}
