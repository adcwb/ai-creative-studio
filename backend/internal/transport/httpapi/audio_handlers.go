package httpapi

import (
	"errors"
	"net/http"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/audioapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func requireAudioService(w http.ResponseWriter, svc *audioapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "database_unavailable", "声音实验室服务尚未就绪，请检查数据库配置")
	return false
}

func writeAudioError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var aErr *audio.Error
	if errors.As(err, &aErr) {
		status := aErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		WriteFieldError(w, status, aErr.Code, aErr.Message, aErr.Field)
		return
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		writeIAMError(w, err)
		return
	}
	writeDomainStorageError(w, err, "声音实验室存储或数据库写入失败")
}

func handleListVoices(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListVoices(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeAudioError(w, err)
			return
		}
		if items == nil {
			items = []audio.VoiceProfile{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCloneVoice(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body audioapp.CloneVoiceInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CloneVoice(r.Context(), subj, body)
		if err != nil {
			writeAudioError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleDeleteVoice(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		id := r.PathValue("id")
		if err := svc.DeleteVoice(r.Context(), subj, id); err != nil {
			writeAudioError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
	}
}

func handleListDubbingProjects(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListDubbingProjects(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeAudioError(w, err)
			return
		}
		if items == nil {
			items = []audio.DubbingProject{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateDubbingProject(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body audioapp.CreateDubbingProjectInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateDubbingProject(r.Context(), subj, body)
		if err != nil {
			writeAudioError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleUpdateDubbingProject(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body audioapp.UpdateDubbingProjectInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdateDubbingProject(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeAudioError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleSynthesizeDubbingLine(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		taskID, proj, err := svc.SynthesizeDubbingLine(r.Context(), subj, r.PathValue("id"), r.PathValue("lineId"))
		if err != nil {
			writeAudioError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, map[string]any{"task_id": taskID, "project": proj})
	}
}

func handleDeleteDubbingProject(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		id := r.PathValue("id")
		if err := svc.DeleteDubbingProject(r.Context(), subj, id); err != nil {
			writeAudioError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
	}
}

func handleExportDubbingBundle(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		filename, zipBytes, err := svc.ExportDubbingBundle(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeAudioError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(zipBytes)
	}
}

func handleListTranscripts(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListTranscripts(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeAudioError(w, err)
			return
		}
		if items == nil {
			items = []audio.Transcript{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateTranscript(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body audioapp.CreateTranscriptInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		tr, taskID, err := svc.CreateTranscript(r.Context(), subj, body)
		if err != nil {
			writeAudioError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, map[string]any{"transcript": tr, "task_id": taskID})
	}
}

func handleUpdateTranscriptSegments(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body struct {
			Segments []audio.TranscriptSegment `json:"segments_json"`
		}
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdateTranscriptSegments(r.Context(), subj, r.PathValue("id"), body.Segments)
		if err != nil {
			writeAudioError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleExportTranscriptSubtitles(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		content, contentType, err := svc.ExportSubtitles(r.Context(), subj, r.PathValue("id"), r.URL.Query().Get("format"))
		if err != nil {
			writeAudioError(w, err)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(content))
	}
}

func handleGenerateSoundFX(svc *audioapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAudioService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body audioapp.GenerateSoundFXInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		taskID, err := svc.GenerateSoundFX(r.Context(), subj, body)
		if err != nil {
			writeAudioError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, map[string]any{"task_id": taskID})
	}
}
