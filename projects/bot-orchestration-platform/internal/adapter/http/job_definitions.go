package http

import (
	"encoding/json"
	"net/http"

	"bop/internal/domain/bot"
	"bop/internal/domain/jobdef"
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

func (s *Server) handleListJobDefinitions(w http.ResponseWriter, r *http.Request) {
	defs, err := s.jobdefs.List(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	out := make([]jobdef.Definition, 0, len(defs))
	for _, d := range defs {
		out = append(out, jobDefinitionView(d))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGetJobDefinition(w http.ResponseWriter, r *http.Request) {
	d, err := s.jobdefs.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, jobDefinitionView(*d))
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
