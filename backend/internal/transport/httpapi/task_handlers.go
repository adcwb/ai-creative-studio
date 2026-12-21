package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
)

func handleListTasks(svc *catalogapp.Service, adminAll bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		limit := 200
		if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				limit = n
			}
		}
		items, err := svc.ListTasks(r.Context(), subj, adminAll, r.URL.Query().Get("workspace_id"), r.URL.Query().Get("status"), limit)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		if items == nil {
			items = []catalog.Task{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleSubmitTask(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body catalogapp.SubmitTaskInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		if hdrKey := strings.TrimSpace(r.Header.Get("Idempotency-Key")); hdrKey != "" && strings.TrimSpace(body.IdempotencyKey) == "" {
			body.IdempotencyKey = hdrKey
		}
		task, created, err := svc.SubmitTask(r.Context(), subj, body)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		WriteJSON(w, status, task)
	}
}

func handleGetTask(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		task, err := svc.GetTask(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, task)
	}
}

func handleCancelTask(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		task, err := svc.CancelTask(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, task)
	}
}

func handleRetryTask(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		task, err := svc.RetryTask(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, task)
	}
}

func handleDeleteTask(svc *catalogapp.Service, media MediaStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		deleted, err := svc.DeleteTask(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		if media != nil && deleted != nil && deleted.Result != nil {
			if key, ok := deleted.Result["storage_key"].(string); ok && strings.HasPrefix(key, "outputs/") {
				_ = media.Delete(r.Context(), key)
			}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": deleted.ID})
	}
}

func handleReclaimTaskLeases(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		count, err := svc.ReclaimExpiredLeases(r.Context(), subj)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"reclaimed": count})
	}
}
