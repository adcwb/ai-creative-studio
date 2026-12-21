package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/assetapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/asset"
)

func requireAssetService(w http.ResponseWriter, svc *assetapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "database_unavailable", "企业资产库服务尚未就绪，请检查数据库配置")
	return false
}

func classifyStorageReason(err error) string {
	if err == nil {
		return "unknown"
	}
	if errors.Is(err, os.ErrNotExist) {
		return "bucket_or_object_not_found"
	}
	if errors.Is(err, os.ErrPermission) {
		return "permission_denied"
	}
	var statusErr interface{ HTTPStatus() int }
	if errors.As(err, &statusErr) {
		switch statusErr.HTTPStatus() {
		case http.StatusUnauthorized, http.StatusForbidden:
			return "access_denied"
		case http.StatusNotFound:
			return "bucket_or_object_not_found"
		default:
			return "upstream_http_error"
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return "network_or_dns"
	}
	return "storage_io_error"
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
	var stErr *assetapp.StorageError
	if errors.As(err, &stErr) {
		slog.Error("asset storage operation failed",
			"stage", stErr.Stage,
			"reason", classifyStorageReason(stErr.Cause),
		)
		msg := "对象存储或数据库写入失败"
		if strings.HasPrefix(stErr.Stage, "blob_") {
			msg = "对象存储写入失败，请检查对象存储端点、凭证与存储桶配置"
		}
		WriteError(w, http.StatusInternalServerError, "storage_error", msg)
		return
	}
	writeDomainStorageError(w, err, "对象存储或数据库写入失败")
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

func handleDeleteAsset(svc *assetapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAssetService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.DeleteAsset(r.Context(), subj, r.PathValue("id")); err != nil {
			writeAssetError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": r.PathValue("id")})
	}
}

func handleListAssetReferences(svc *assetapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAssetService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListAssetReferences(r.Context(), subj, r.URL.Query().Get("id"))
		if err != nil {
			writeAssetError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleInitUpload(svc *assetapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAssetService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body assetapp.InitUploadInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		detail, err := svc.InitUpload(r.Context(), subj, body)
		if err != nil {
			writeAssetError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, detail)
	}
}

func handleGetUpload(svc *assetapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAssetService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		detail, err := svc.GetUpload(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeAssetError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, detail)
	}
}

func handleUploadPart(svc *assetapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAssetService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		partNum, err := strconv.Atoi(r.PathValue("partNumber"))
		if err != nil || partNum < 1 {
			WriteFieldError(w, http.StatusBadRequest, "validation_error", "分片序号必须为正整数", "part_number")
			return
		}
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(5 * time.Minute))
		r.Body = http.MaxBytesReader(w, r.Body, asset.MaxUploadChunkSize+1024)
		part, err := svc.UploadPart(r.Context(), subj, r.PathValue("id"), partNum, r.Header.Get("X-Chunk-SHA256"), r.Body)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				WriteFieldError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "分片体超出允许上限", "part_size")
				return
			}
			writeAssetError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, part)
	}
}

func handleCompleteUpload(svc *assetapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAssetService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		created, err := svc.CompleteUpload(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeAssetError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleCancelUpload(svc *assetapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAssetService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.CancelUpload(r.Context(), subj, r.PathValue("id")); err != nil {
			writeAssetError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"cancelled": true, "id": r.PathValue("id")})
	}
}

func parseHTTPRange(header string, totalSize int64) (start, end int64, ok bool) {
	if totalSize <= 0 || !strings.HasPrefix(header, "bytes=") {
		return 0, 0, false
	}
	spec := strings.TrimSpace(strings.TrimPrefix(header, "bytes="))
	if spec == "" || strings.Contains(spec, ",") {
		return 0, 0, false
	}
	left, right, hasDash := strings.Cut(spec, "-")
	if !hasDash {
		return 0, 0, false
	}
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	if left == "" {
		suffixLen, err := strconv.ParseInt(right, 10, 64)
		if err != nil || suffixLen <= 0 {
			return 0, 0, false
		}
		if suffixLen > totalSize {
			suffixLen = totalSize
		}
		return totalSize - suffixLen, totalSize - 1, true
	}
	s, err := strconv.ParseInt(left, 10, 64)
	if err != nil || s < 0 || s >= totalSize {
		return 0, 0, false
	}
	e := totalSize - 1
	if right != "" {
		parsedEnd, err := strconv.ParseInt(right, 10, 64)
		if err != nil || parsedEnd < s {
			return 0, 0, false
		}
		if parsedEnd < e {
			e = parsedEnd
		}
	}
	return s, e, true
}

func handleGetMedia(store MediaStore, assetSvc *assetapp.Service, catSvc *catalogapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subj, _, ok := subjectFromRequest(r)
		if !ok {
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

		// Resource-level authorization before reading bytes from storage
		if strings.HasPrefix(cleanKey, "assets/") && assetSvc != nil {
			if err := assetSvc.AuthorizeMediaKey(r.Context(), subj, cleanKey); err != nil {
				writeAssetError(w, err)
				return
			}
		} else if strings.HasPrefix(cleanKey, "outputs/") && catSvc != nil {
			parts := strings.Split(cleanKey, "/")
			wsID := ""
			taskID := ""
			if len(parts) >= 2 {
				wsID = parts[1]
			}
			if len(parts) >= 3 {
				base := parts[len(parts)-1]
				taskID = strings.TrimSuffix(base, filepath.Ext(base))
			}
			if err := catSvc.AuthorizeOutputMedia(r.Context(), subj, wsID, taskID); err != nil {
				writeAssetError(w, err)
				return
			}
		}

		ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(cleanKey)))
		if ct == "" {
			ct = "application/octet-stream"
		}
		rangeHdr := strings.TrimSpace(r.Header.Get("Range"))

		if rs, ok := store.(MediaRangeStore); ok {
			totalSize, statCT, err := rs.StatObject(r.Context(), cleanKey)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					WriteError(w, http.StatusNotFound, "not_found", "媒体文件不存在")
					return
				}
				WriteError(w, http.StatusBadGateway, "storage_error", "读取对象存储文件失败")
				return
			}
			if ct == "application/octet-stream" && statCT != "" {
				ct = statCT
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Accept-Ranges", "bytes")
			w.Header().Set("Cache-Control", "private, max-age=86400")
			w.Header().Set("X-Content-Type-Options", "nosniff")

			if rangeHdr != "" && totalSize >= 0 {
				start, end, valid := parseHTTPRange(rangeHdr, totalSize)
				if !valid {
					w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", totalSize))
					w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
					return
				}
				rc, _, _, err := rs.GetRangeStream(r.Context(), cleanKey, start, end)
				if err != nil {
					if errors.Is(err, os.ErrNotExist) {
						WriteError(w, http.StatusNotFound, "not_found", "媒体文件不存在")
						return
					}
					WriteError(w, http.StatusBadGateway, "storage_error", "读取对象存储文件失败")
					return
				}
				defer rc.Close()
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, totalSize))
				w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = io.Copy(w, rc)
				return
			}
			if totalSize >= 0 {
				w.Header().Set("Content-Length", strconv.FormatInt(totalSize, 10))
			}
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

		w.Header().Set("Content-Type", ct)
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.Header().Set("X-Content-Type-Options", "nosniff")

		if rangeHdr != "" {
			data, readErr := io.ReadAll(rc)
			if readErr != nil {
				WriteError(w, http.StatusBadGateway, "storage_error", "读取对象存储文件失败")
				return
			}
			totalSize := int64(len(data))
			start, end, valid := parseHTTPRange(rangeHdr, totalSize)
			if !valid {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", totalSize))
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, totalSize))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = io.Copy(w, bytes.NewReader(data[start:end+1]))
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, rc)
	}
}
