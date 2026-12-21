package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/dramaapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/editorapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func requireEditorService(w http.ResponseWriter, svc *editorapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "database_unavailable", "有声剪辑台服务尚未就绪，请检查数据库配置")
	return false
}

func writeEditorError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var eErr *editor.Error
	if errors.As(err, &eErr) {
		status := eErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		WriteFieldError(w, status, eErr.Code, eErr.Message, eErr.Field)
		return
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		writeIAMError(w, err)
		return
	}
	writeDomainStorageError(w, err, "剪辑工程存储或数据库写入失败")
}

func handleListEditorProjects(svc *editorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireEditorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListProjects(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeEditorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateEditorProject(svc *editorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireEditorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body editorapp.CreateProjectInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateProject(r.Context(), subj, body)
		if err != nil {
			writeEditorError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleGetEditorProject(svc *editorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireEditorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		proj, err := svc.GetProject(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeEditorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, proj)
	}
}

func handleEditorStoryboardSource(svc *editorapp.Service, dramaSvc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireEditorService(w, svc) || !requireDramaService(w, dramaSvc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		project, err := svc.GetProject(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeEditorError(w, err)
			return
		}
		var shotIDs []string
		for _, track := range project.Tracks {
			if track.Kind != editor.TrackVideo {
				continue
			}
			for _, clip := range track.Clips {
				if id := editorapp.DramaShotID(clip.ID); id != "" {
					shotIDs = append(shotIDs, id)
				}
			}
		}
		source, err := dramaSvc.FindEditorSource(r.Context(), subj, project.WorkspaceID, shotIDs)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"source": source})
	}
}

func handleUpdateEditorProject(svc *editorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireEditorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body editorapp.UpdateProjectInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdateProject(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeEditorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleDeleteEditorProject(svc *editorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireEditorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		id := r.PathValue("id")
		if err := svc.DeleteProject(r.Context(), subj, id); err != nil {
			writeEditorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
	}
}

func handleEditorRoughCut(svc *editorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireEditorService(w, svc) {
			return
		}
		actor, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute))
		project, err := svc.CreateRoughCut(r.Context(), actor, r.PathValue("id"))
		if err != nil {
			writeEditorError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, project)
	}
}

func handleTriggerEditorRender(svc *editorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireEditorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		taskID, proj, err := svc.TriggerRenderMP4(r.Context(), subj, r.PathValue("id"), r.URL.Query().Get("subtitles"))
		if err != nil {
			writeEditorError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, map[string]any{"task_id": taskID, "project": proj})
	}
}

func handleExportJianYingDraft(svc *editorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireEditorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		filename, zipBytes, err := svc.ExportJianYingDraft(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeEditorError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(zipBytes)
	}
}
