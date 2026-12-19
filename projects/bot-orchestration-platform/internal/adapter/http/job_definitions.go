package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"bop/internal/domain/apperr"
	"bop/internal/domain/bot"
	"bop/internal/domain/jobdef"
	"bop/internal/domain/workflow"
	"bop/internal/usecase/jobregistry"
)

// putJobDefinitionRequest คือ JSON body ของ PUT /job-definitions/{name} (ชื่ออยู่ใน path) — แทนที่ทั้งก้อน
// ไม่ใช่ partial patch field ที่ไม่ส่งจึงกลับเป็นค่าว่าง/ไม่ตั้ง
type putJobDefinitionRequest struct {
	Description           string            `json:"description"`
	TaskQueue             string            `json:"task_queue"`
	ConfigSchema          []bot.ConfigField `json:"config_schema"`
	DefaultTimeoutSeconds *int              `json:"default_timeout_seconds"`
	DefaultMaxAttempts    *int              `json:"default_max_attempts"`
}

// jobDefinitionView ทำให้ config_schema เป็น [] เสมอ (ไม่ใช่ null) เพื่อให้ client วนอ่านได้เลย
func jobDefinitionView(d jobdef.Definition) jobdef.Definition {
	if d.ConfigSchema == nil {
		d.ConfigSchema = []bot.ConfigField{}
	}
	return d
}

// jobDefinitionWithStatus คือรูปแบบของ GET: Job Definition พร้อม workers_online (จำนวน worker ที่ดึงคิวอยู่
// null = ไม่ทราบ เช่น ถาม Temporal ไม่ได้) — response ของ PUT ไม่มี field นี้
type jobDefinitionWithStatus struct {
	jobdef.Definition
	WorkersOnline *int `json:"workers_online"`
}

func withStatusView(d jobregistry.DefinitionStatus) jobDefinitionWithStatus {
	return jobDefinitionWithStatus{Definition: jobDefinitionView(d.Definition), WorkersOnline: d.WorkersOnline}
}

func (s *Server) handleListJobDefinitions(w http.ResponseWriter, r *http.Request) {
	defs, err := s.jobdefs.ListWithStatus(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	out := make([]jobDefinitionWithStatus, 0, len(defs))
	for _, d := range defs {
		out = append(out, withStatusView(d))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGetJobDefinition(w http.ResponseWriter, r *http.Request) {
	d, err := s.jobdefs.GetWithStatus(r.Context(), r.PathValue("name"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, withStatusView(*d))
}

// handlePutJobDefinition สร้างหรือแทนที่ทั้งก้อน: 201 เมื่อสร้างใหม่ 200 เมื่อแก้ของเดิม
func (s *Server) handlePutJobDefinition(w http.ResponseWriter, r *http.Request) {
	var req putJobDefinitionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	d, created, err := s.jobdefs.Upsert(r.Context(), r.PathValue("name"), jobregistry.Input{
		Description: req.Description, TaskQueue: req.TaskQueue, ConfigSchema: req.ConfigSchema,
		DefaultTimeoutSeconds: req.DefaultTimeoutSeconds, DefaultMaxAttempts: req.DefaultMaxAttempts,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, jobDefinitionView(d))
}

func (s *Server) handleDeleteJobDefinition(w http.ResponseWriter, r *http.Request) {
	if err := s.jobdefs.Delete(r.Context(), r.PathValue("name")); err != nil {
		writeAppError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// runJobDefinitionRequest คือ body ของ POST /job-definitions/{name}/runs (ทุก field ไม่บังคับ — Job ที่ไม่มีช่อง
// config บังคับสั่งรันด้วย body ว่างได้) timeout_seconds ว่าง/0 = ใช้ค่าเริ่มต้นของ Job
type runJobDefinitionRequest struct {
	Config         bot.Config `json:"config"`
	TimeoutSeconds int        `json:"timeout_seconds"`
	MaxAttempts    *int       `json:"max_attempts"`
}

// handleRunJobDefinition สั่งรัน Job ในทะเบียนหนึ่งครั้ง = Workflow Run หนึ่ง Step ที่ใช้ชื่อ Job เป็นชื่อ workflow
// (workflow ID ขึ้นต้นด้วยชื่อ Job จึงค้นหาในหน้า Workflow Runs ได้) ตอบ 202 ทันทีเหมือน POST /workflow-runs
// การแปลงเป็นคิวของ Job และการตรวจ config บังคับทำที่ workflowrun.Service.Start ผ่าน resolver
func (s *Server) handleRunJobDefinition(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	def, err := s.jobdefs.Get(r.Context(), name)
	if err != nil {
		writeAppError(w, err)
		return
	}
	// ไม่มี worker ดึงคิวอยู่ = Run จะค้างเงียบๆ จึงปฏิเสธ (409) ข้ามได้ด้วย ?force=true เฉพาะการสั่งรันครั้งเดียว
	// เท่านั้น Schedule ไม่ถูกบล็อกด้วยสถานะนี้
	if r.URL.Query().Get("force") != "true" {
		if err := s.jobdefs.CheckWorkers(r.Context(), *def); err != nil {
			writeAppError(w, err)
			return
		}
	}
	var req runJobDefinitionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if req.TimeoutSeconds < 0 {
		http.Error(w, "timeout_seconds must not be negative", http.StatusBadRequest)
		return
	}

	run, err := s.runs.Start(r.Context(), name, []workflow.Step{{
		BotName: name, Config: req.Config, TimeoutSeconds: req.TimeoutSeconds, MaxAttempts: req.MaxAttempts,
	}})
	if err != nil {
		if errors.Is(err, apperr.ErrInvalid) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusAccepted, createWorkflowRunResponse{WorkflowID: run.WorkflowID, RunID: run.RunID})
}
