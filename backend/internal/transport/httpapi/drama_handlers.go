package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/dramaapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/drama"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func requireDramaService(w http.ResponseWriter, svc *dramaapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "database_unavailable", "漫剧工坊服务尚未就绪，请检查数据库配置")
	return false
}

func writeDramaError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var dErr *drama.Error
	if errors.As(err, &dErr) {
		status := dErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		WriteFieldError(w, status, dErr.Code, dErr.Message, dErr.Field)
		return
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		writeIAMError(w, err)
		return
	}
	var editorErr *editor.Error
	if errors.As(err, &editorErr) {
		writeEditorError(w, err)
		return
	}
	var catalogErr *catalog.Error
	if errors.As(err, &catalogErr) {
		writeCatalogError(w, err)
		return
	}
	writeDomainStorageError(w, err, "漫剧存储或数据库写入失败")
}

func handleListDramaSeries(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListSeries(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateDramaSeries(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body dramaapp.CreateSeriesInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateSeries(r.Context(), subj, body)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleGetDramaSeriesDetail(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		detail, err := svc.GetSeriesDetail(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, detail)
	}
}

func handleUpdateDramaSeries(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body dramaapp.UpdateSeriesInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdateSeries(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleUpsertDramaAsset(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body dramaapp.UpsertAssetInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		asset, err := svc.UpsertAsset(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, asset)
	}
}

func handleCreateDramaEpisode(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body dramaapp.CreateEpisodeInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		ep, err := svc.CreateEpisode(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, ep)
	}
}

func handleUpdateDramaEpisode(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body dramaapp.UpdateEpisodeInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		ep, err := svc.UpdateEpisode(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, ep)
	}
}

func handleReorderDramaShots(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body dramaapp.ReorderShotsInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		items, err := svc.ReorderShots(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleBatchGenerateDramaEpisode(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body dramaapp.BatchGenerateInput
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		res, err := svc.BatchGenerateEpisode(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, res)
	}
}

func handleListDramaShots(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		shots, err := svc.ListShots(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": shots})
	}
}

func handleUpsertDramaShot(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body dramaapp.UpsertShotInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		sh, err := svc.UpsertShot(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, sh)
	}
}

func handleCheckDramaContinuity(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		conflicts, err := svc.CheckEpisodeContinuity(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"conflicts": conflicts})
	}
}

func handleRepairDramaContinuity(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body dramaapp.RepairContinuityInput
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		res, err := svc.RepairEpisodeContinuity(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleGenerateDramaShotCandidate(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body struct {
			SlotCode string `json:"slot_code,omitempty"`
			Kind     string `json:"kind,omitempty"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		taskID, sh, err := svc.GenerateShotCandidate(r.Context(), subj, r.PathValue("id"), r.PathValue("shotId"), body.SlotCode, body.Kind)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, map[string]any{"task_id": taskID, "shot": sh})
	}
}

func handlePushDramaEpisodeToEditor(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body struct {
			ProjectID string `json:"editor_project_id"`
		}
		if r.ContentLength != 0 && !DecodeJSON(w, r, &body) {
			return
		}
		projID, count, err := svc.PushEpisodeToEditorProject(r.Context(), subj, r.PathValue("id"), body.ProjectID)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, map[string]any{"editor_project_id": projID, "clips_count": count})
	}
}

func handleDraftStoryBible(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body dramaapp.BibleDraftInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		result, err := svc.DraftStoryBible(ctx, subj, r.PathValue("id"), body)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, result)
	}
}

func handleGenerateDramaFromScene(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body dramaapp.GenerateFromSceneInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		genCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
		defer cancel()
		res, err := svc.GenerateEpisodeFromScene(genCtx, subj, r.PathValue("id"), body)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, res)
	}
}

func handleGenerateDramaStoryboard(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		genCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
		defer cancel()
		res, err := svc.GenerateStoryboardFromEpisode(genCtx, subj, r.PathValue("id"))
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, res)
	}
}

func handleListDramaGenerationRuns(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListGenerationRuns(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleSelectDramaShotCandidate(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body struct {
			CandidateID string `json:"candidate_id"`
		}
		if !DecodeJSON(w, r, &body) {
			return
		}
		sh, err := svc.SelectShotCandidate(r.Context(), subj, r.PathValue("id"), r.PathValue("shotId"), body.CandidateID)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, sh)
	}
}

func handleDeleteDramaSeries(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.DeleteSeries(r.Context(), subj, r.PathValue("id")); err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": r.PathValue("id")})
	}
}

func handleDeleteDramaAsset(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.DeleteAsset(r.Context(), subj, r.PathValue("id"), r.PathValue("assetId")); err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": r.PathValue("assetId")})
	}
}

func handleDeleteDramaEpisode(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.DeleteEpisode(r.Context(), subj, r.PathValue("id")); err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": r.PathValue("id")})
	}
}

func handleDeleteDramaShot(svc *dramaapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDramaService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.DeleteShot(r.Context(), subj, r.PathValue("id"), r.PathValue("shotId")); err != nil {
			writeDramaError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": r.PathValue("shotId")})
	}
}
