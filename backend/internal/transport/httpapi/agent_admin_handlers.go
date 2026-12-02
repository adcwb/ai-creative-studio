package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func requireAgentService(w http.ResponseWriter, svc *agentapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "database_unavailable", "Agent、Skills 与 MCP 服务尚未就绪")
	return false
}

func writeAgentError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var agErr *agentic.Error
	if errors.As(err, &agErr) {
		status := agErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		WriteFieldError(w, status, agErr.Code, agErr.Message, agErr.Field)
		return
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		writeIAMError(w, err)
		return
	}
	WriteError(w, http.StatusInternalServerError, "storage_error", "Agent 服务内部处理失败")
}

func handleListSkills(svc *agentapp.Service, adminView bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListSkills(r.Context(), subj, adminView)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		if items == nil {
			items = []agentic.Skill{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateSkill(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.CreateSkillInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateSkill(r.Context(), subj, body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handlePublishSkillVersion(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.PublishSkillVersionInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.PublishSkillVersion(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, updated)
	}
}

func handleListSkillVersions(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListSkillVersions(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeAgentError(w, err)
			return
		}
		if items == nil {
			items = []agentic.SkillVersion{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleDryRunSkill(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body struct {
			Prompt string         `json:"prompt"`
			Inputs map[string]any `json:"inputs_json"`
		}
		if !DecodeJSON(w, r, &body) {
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		run, err := svc.DryRunSkill(r.Context(), subj, r.PathValue("id"), body.Prompt, body.Inputs)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, run)
	}
}

func handleListMCPServers(svc *agentapp.Service, adminView bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, roleCodes, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListMCPServers(r.Context(), subj, adminView, roleCodes)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		if items == nil {
			items = []agentic.MCPServer{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateMCPServer(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.CreateMCPServerInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateMCPServer(r.Context(), subj, body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleUpdateMCPServer(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.UpdateMCPServerInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdateMCPServer(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleDeleteMCPServer(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		id := r.PathValue("id")
		if err := svc.DeleteMCPServer(r.Context(), subj, id); err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
	}
}

func handleProbeMCPServer(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		srv, err := svc.ProbeMCPServer(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, srv)
	}
}
