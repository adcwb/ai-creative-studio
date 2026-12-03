package httpapi

import (
	"errors"
	"net/http"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func requireCatalogService(w http.ResponseWriter, svc *catalogapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "database_unavailable", "模型目录与算力服务尚未就绪，请检查数据库配置")
	return false
}

func subjectFromRequest(r *http.Request) (iam.SubjectContext, []string, bool) {
	resolved := sessionFromContext(r.Context())
	if resolved == nil {
		return iam.SubjectContext{}, nil, false
	}
	return resolved.Subject, resolved.User.RoleCodes, true
}

func writeDomainStorageError(w http.ResponseWriter, err error, fallbackMessage string) {
	if err == nil {
		return
	}
	var catErr *catalog.Error
	if errors.As(err, &catErr) {
		status := catErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		WriteFieldError(w, status, catErr.Code, catErr.Message, catErr.Field)
		return
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		writeIAMError(w, err)
		return
	}
	WriteError(w, http.StatusInternalServerError, "storage_error", fallbackMessage)
}

func writeCatalogError(w http.ResponseWriter, err error) {
	writeDomainStorageError(w, err, "模型与算力目录处理失败")
}

func handleListProviders(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录后才能访问")
			return
		}
		items, err := svc.ListProviders(r.Context(), subj)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		if items == nil {
			items = []catalog.Provider{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateProvider(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body catalogapp.CreateProviderInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateProvider(r.Context(), subj, body)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleUpdateProvider(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body catalogapp.UpdateProviderInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdateProvider(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleDeleteProvider(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		id := r.PathValue("id")
		if err := svc.DeleteProvider(r.Context(), subj, id); err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
	}
}

func handleProbeProvider(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		prov, err := svc.ProbeProvider(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, prov)
	}
}

func handleDiscoverProviderModels(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.DiscoverProviderModels(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		if items == nil {
			items = []catalog.UpstreamModel{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleSyncProviderModels(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		res, err := svc.SyncProviderModels(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleListComputeNodes(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListComputeNodes(r.Context(), subj)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		if items == nil {
			items = []catalog.ComputeNode{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateComputeNode(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body catalogapp.CreateComputeNodeInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateComputeNode(r.Context(), subj, body)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleUpdateComputeNode(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body catalogapp.UpdateComputeNodeInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdateComputeNode(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleNodeHeartbeat(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body catalogapp.HeartbeatInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.RecordNodeHeartbeat(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleProbeComputeNode(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		node, err := svc.ProbeNode(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, node)
	}
}

func handleListModels(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListModels(r.Context(), subj)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		if items == nil {
			items = []catalog.Model{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateModel(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body catalogapp.CreateModelInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateModel(r.Context(), subj, body)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleUpdateModel(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body catalogapp.UpdateModelInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdateModel(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleUpsertCapability(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body catalogapp.UpsertCapabilityInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		saved, err := svc.UpsertCapability(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, saved)
	}
}

func handleListSlots(svc *catalogapp.Service, adminView bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListSlotBindings(r.Context(), subj, adminView)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		if items == nil {
			items = []catalogapp.ResolvedSlotView{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleUpdateSlotBinding(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body catalogapp.UpdateSlotBindingInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdateSlotBinding(r.Context(), subj, r.PathValue("slotCode"), body)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleListUsageSummaries(svc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCatalogService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.SummarizeUsage(r.Context(), subj, r.URL.Query().Get("dept_id"))
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		if items == nil {
			items = []catalog.UsageSummary{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}
