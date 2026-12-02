package httpapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/assetapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/asset"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func requireAssetService(w http.ResponseWriter, svc *assetapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "database_unavailable", "企业资产库服务尚未就绪，请检查数据库配置")
	return false
}

func writeAssetError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var aErr *asset.Error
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
	writeCatalogError(w, err)
}

func handleListAssets(svc *assetapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAssetService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListAssets(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeAssetError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateAsset(svc *assetapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAssetService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body assetapp.CreateAssetInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateAsset(r.Context(), subj, body)
		if err != nil {
			writeAssetError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleGetMedia(store MediaStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if sessionFromContext(r.Context()) == nil {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if store == nil {
			WriteError(w, http.StatusServiceUnavailable, "storage_unavailable", "对象存储尚未就绪")
			return
		}
		rawKey := strings.TrimLeft(strings.TrimSpace(r.PathValue("key")), "/")
		if rawKey == "" || strings.Contains(rawKey, "\\") || strings.ContainsRune(rawKey, 0) {
			WriteError(w, http.StatusBadRequest, "invalid_media_key", "无效的媒体路径")
			return
		}
		cleanKey := path.Clean(rawKey)
		if cleanKey == "." || cleanKey == ".." || strings.HasPrefix(cleanKey, "../") ||
			(!strings.HasPrefix(cleanKey, "outputs/") && !strings.HasPrefix(cleanKey, "assets/")) {
			WriteError(w, http.StatusBadRequest, "invalid_media_key", "无效的媒体路径")
			return
		}
		rc, err := store.GetStream(r.Context(), cleanKey)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				WriteError(w, http.StatusNotFound, "not_found", "媒体文件不存在")
				return
			}
			WriteError(w, http.StatusBadGateway, "storage_error", "读取对象存储文件失败")
			return
		}
		defer rc.Close()

		ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(cleanKey)))
		if ct == "" {
			ct = "application/octet-stream"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, rc)
	}
}
