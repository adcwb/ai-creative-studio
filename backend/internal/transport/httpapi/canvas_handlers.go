package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/canvasapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/canvas"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func requireCanvasService(w http.ResponseWriter, svc *canvasapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "database_unavailable", "无限设计画布服务尚未就绪，请检查数据库配置")
	return false
}

func writeCanvasError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var cErr *canvas.Error
	if errors.As(err, &cErr) {
		status := cErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		WriteFieldError(w, status, cErr.Code, cErr.Message, cErr.Field)
		return
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		writeIAMError(w, err)
		return
	}
	writeDomainStorageError(w, err, "画布存储或数据库写入失败")
}

func handleListCanvasBoards(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListBoards(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		if items == nil {
			items = []canvas.Board{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateCanvasBoard(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body canvasapp.CreateBoardInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateBoard(r.Context(), subj, body)
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleGetCanvasBoard(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		snap, err := svc.GetBoardSnapshot(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, snap)
	}
}

func handleCreateCanvasNode(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body canvasapp.CreateNodeInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateNode(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleUpdateCanvasNode(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body canvasapp.UpdateNodeInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdateNode(r.Context(), subj, r.PathValue("id"), r.PathValue("nodeId"), body)
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleDeleteCanvasNode(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		nodeID := r.PathValue("nodeId")
		if err := svc.DeleteNode(r.Context(), subj, r.PathValue("id"), nodeID); err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": nodeID})
	}
}

func handleUpdatePosterLayers(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body struct {
			Layers []canvas.PosterLayer `json:"layers"`
		}
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdatePosterLayers(r.Context(), subj, r.PathValue("id"), r.PathValue("nodeId"), body.Layers)
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleCreateCanvasEdge(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body canvasapp.CreateEdgeInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateEdge(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleDeleteCanvasEdge(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		edgeID := r.PathValue("edgeId")
		if err := svc.DeleteEdge(r.Context(), subj, r.PathValue("id"), edgeID); err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": edgeID})
	}
}

func handleGenerateCanvasMultiModel(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body canvas.MultiModelGenerateRequest
		if !DecodeJSON(w, r, &body) {
			return
		}
		if hdrKey := strings.TrimSpace(r.Header.Get("Idempotency-Key")); hdrKey != "" && strings.TrimSpace(body.IdempotencyKey) == "" {
			body.IdempotencyKey = hdrKey
		}
		res, err := svc.GenerateMultiModel(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, res)
	}
}

func handleCanvasInpaint(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body canvasapp.InpaintRequest
		if !DecodeJSON(w, r, &body) {
			return
		}
		res, err := svc.SubmitInpaintOrCutout(r.Context(), subj, r.PathValue("id"), r.PathValue("nodeId"), body)
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, res)
	}
}

func handleExportCanvasPackage(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "zip") {
			filename, zipBytes, err := svc.ExportBoardZip(r.Context(), subj, r.PathValue("id"))
			if err != nil {
				writeCanvasError(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/zip")
			w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(zipBytes)
			return
		}
		pkg, err := svc.ExportBoardPackage(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, pkg)
	}
}

func handleRunComfyNode(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body canvasapp.RunComfyNodeRequest
		if !DecodeJSON(w, r, &body) {
			return
		}
		res, err := svc.RunComfyNode(r.Context(), subj, r.PathValue("id"), r.PathValue("nodeId"), body)
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, res)
	}
}

func handleRenameCanvasBoard(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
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
		updated, err := svc.RenameBoard(r.Context(), subj, r.PathValue("id"), body.Title)
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleDuplicateCanvasBoard(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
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
		if r.ContentLength > 0 {
			if !DecodeJSON(w, r, &body) {
				return
			}
		}
		created, err := svc.DuplicateBoard(r.Context(), subj, r.PathValue("id"), body.Title)
		if err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleDeleteCanvasBoard(svc *canvasapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireCanvasService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		boardID := r.PathValue("id")
		if err := svc.DeleteBoard(r.Context(), subj, boardID); err != nil {
			writeCanvasError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": boardID})
	}
}
