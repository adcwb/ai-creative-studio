package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/diagnostics"
)

func safeSSEError(err error) map[string]any {
	var agErr *agentic.Error
	if errors.As(err, &agErr) {
		return map[string]any{
			"error_code":    diagnostics.SafeCode(agErr.Code),
			"error_message": agErr.Message,
		}
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		return map[string]any{
			"error_code":    diagnostics.SafeCode(iamErr.Code),
			"error_message": iamErr.Message,
		}
	}
	var catErr *catalog.Error
	if errors.As(err, &catErr) {
		return map[string]any{
			"error_code":    diagnostics.SafeCode(catErr.Code),
			"error_message": catErr.Message,
		}
	}
	return map[string]any{
		"error_code":    diagnostics.SafeCode("provider_error"),
		"error_message": "AI 导演执行中断，请稍后重试或联系管理员查看诊断编号",
	}
}

func handleListCopilotThreads(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		limit := 50
		if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				limit = n
			}
		}
		items, err := svc.ListCopilotThreads(r.Context(), subj, r.URL.Query().Get("workspace_id"), limit)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleGetCopilotThread(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		thread, runs, err := svc.GetCopilotThread(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"thread": thread, "runs": runs})
	}
}

func handleRenameCopilotThread(svc *agentapp.Service) http.HandlerFunc {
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
			Title string `json:"title"`
		}
		if !DecodeJSON(w, r, &body) {
			return
		}
		thread, err := svc.RenameCopilotThread(r.Context(), subj, r.PathValue("id"), body.Title)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, thread)
	}
}

func handleDeleteCopilotThread(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.DeleteCopilotThread(r.Context(), subj, r.PathValue("id")); err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": r.PathValue("id")})
	}
}

func handleListCopilotRuns(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		limit := 20
		if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				limit = n
			}
		}
		items, err := svc.ListCopilotRuns(r.Context(), subj, limit)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		if items == nil {
			items = []agentic.CopilotRun{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func beginSSE(w http.ResponseWriter) (http.Flusher, bool) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, false
	}
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	return flusher, true
}

func writeSSEFrame(w http.ResponseWriter, flusher http.Flusher, eventType string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventType, raw); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

func handleStartCopilotRun(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, roleCodes, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.StartCopilotRunInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		body.RoleCodes = roleCodes

		wantsSSE := strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/event-stream")
		if !wantsSSE {
			run, err := svc.StartCopilotRun(r.Context(), subj, body, nil)
			if err != nil {
				writeAgentError(w, err)
				return
			}
			WriteJSON(w, http.StatusOK, run)
			return
		}

		var flusher http.Flusher
		headersSent := false
		emit := func(ev agentic.CopilotEvent) error {
			if !headersSent {
				var okFl bool
				flusher, okFl = beginSSE(w)
				if !okFl {
					return agentic.NewError(500, "http_transport_error", "当前响应不支持流式刷新")
				}
				headersSent = true
			}
			return writeSSEFrame(w, flusher, ev.Type, ev)
		}

		run, err := svc.StartCopilotRun(r.Context(), subj, body, emit)
		if err != nil {
			if !headersSent {
				writeAgentError(w, err)
				return
			}
			_ = writeSSEFrame(w, flusher, "error", safeSSEError(err))
			return
		}
		if headersSent {
			_ = writeSSEFrame(w, flusher, "run_summary", run)
		} else {
			WriteJSON(w, http.StatusOK, run)
		}
	}
}

func handleResumeCopilotRun(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, roleCodes, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.ResumeCopilotRunInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		wantsSSE := strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/event-stream")
		if !wantsSSE {
			run, err := svc.ResumeCopilotRun(r.Context(), subj, r.PathValue("id"), body, roleCodes, nil)
			if err != nil {
				writeAgentError(w, err)
				return
			}
			WriteJSON(w, http.StatusOK, run)
			return
		}

		var flusher http.Flusher
		headersSent := false
		emit := func(ev agentic.CopilotEvent) error {
			if !headersSent {
				var okFl bool
				flusher, okFl = beginSSE(w)
				if !okFl {
					return agentic.NewError(500, "http_transport_error", "当前响应不支持流式刷新")
				}
				headersSent = true
			}
			return writeSSEFrame(w, flusher, ev.Type, ev)
		}

		run, err := svc.ResumeCopilotRun(r.Context(), subj, r.PathValue("id"), body, roleCodes, emit)
		if err != nil {
			if !headersSent {
				writeAgentError(w, err)
				return
			}
			_ = writeSSEFrame(w, flusher, "error", safeSSEError(err))
			return
		}
		if headersSent {
			_ = writeSSEFrame(w, flusher, "run_summary", run)
		} else {
			WriteJSON(w, http.StatusOK, run)
		}
	}
}

func handleRejectCopilotRun(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.ResumeCopilotRunInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		run, err := svc.RejectCopilotRun(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, run)
	}
}

// --- Copywriting Drafts, Compliance Check, Creative Templates & Workflow Runs ---

func handleListCopywritingDrafts(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListCopywritingDrafts(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateCopywritingDraft(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.UpsertCopywritingDraftInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		item, err := svc.CreateCopywritingDraft(r.Context(), subj, body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, item)
	}
}

func handleUpdateCopywritingDraft(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.UpsertCopywritingDraftInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		item, err := svc.UpdateCopywritingDraft(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, item)
	}
}

func handleDeleteCopywritingDraft(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.DeleteCopywritingDraft(r.Context(), subj, r.PathValue("id")); err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": r.PathValue("id")})
	}
}

func handleCopywritingComplianceCheck(svc *agentapp.Service) http.HandlerFunc {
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
			Text string `json:"text"`
		}
		if !DecodeJSON(w, r, &body) {
			return
		}
		issues, err := svc.CheckCopywritingCompliance(r.Context(), subj, body.Text)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"issues": issues, "passed": len(issues) == 0})
	}
}

func handleListCreativeTemplates(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListCreativeTemplates(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateCreativeTemplate(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.CreateCreativeTemplateInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		item, err := svc.CreateCreativeTemplate(r.Context(), subj, body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, item)
	}
}

func handleDeleteCreativeTemplate(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.DeleteCreativeTemplate(r.Context(), subj, r.PathValue("id")); err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": r.PathValue("id")})
	}
}

func handleListWorkflowRuns(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		limit := 30
		if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				limit = n
			}
		}
		items, err := svc.ListWorkflowRuns(r.Context(), subj, r.URL.Query().Get("workspace_id"), limit)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleGetWorkflowRun(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		item, err := svc.GetWorkflowRun(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, item)
	}
}

func handleStartWorkflowRun(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.StartWorkflowRunInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		item, err := svc.StartWorkflowRun(r.Context(), subj, body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, item)
	}
}

func handleStartBatchWorkflowRuns(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.StartBatchWorkflowRunsInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		items, err := svc.StartBatchWorkflowRuns(r.Context(), subj, body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, map[string]any{"items": items, "count": len(items)})
	}
}
