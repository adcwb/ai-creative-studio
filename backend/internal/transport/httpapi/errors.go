// Package httpapi implements the HTTP transport, security middlewares, and JSON handlers.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/platform/diagnostics"
)

// BuildRevision is injected at build time via -ldflags.
var BuildRevision = "dev"

const maxJSONBodyBytes int64 = 1 << 20 // 1 MiB

// ErrorDetail matches the OpenAPI ErrorDetail component schema.
type ErrorDetail struct {
	Code          string `json:"code"`
	Message       string `json:"message"`
	RequestID     string `json:"request_id"`
	CorrelationID string `json:"correlation_id"`
	Category      string `json:"category"`
	Suggestion    string `json:"suggestion"`
	CauseKnown    bool   `json:"cause_known"`
	Field         string `json:"field,omitempty"`
}

// ErrorEnvelope is the unified JSON error response wrapper.
type ErrorEnvelope struct {
	Error ErrorDetail `json:"error"`
}

// WriteJSON encodes payload as UTF-8 JSON with the given HTTP status code.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "internal_error", "响应序列化失败")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

// WriteError emits a unified ErrorEnvelope response sanitized through diagnostics.SafeCode.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteFieldError(w, status, code, message, "")
}

// WriteFieldError emits a unified ErrorEnvelope response with an optional offending field name.
func WriteFieldError(w http.ResponseWriter, status int, code, message, field string) {
	safe := diagnostics.SafeCode(code)
	d := recordDiagnostic(w, status, safe)
	env := ErrorEnvelope{
		Error: ErrorDetail{
			Code:          safe,
			Message:       message,
			RequestID:     d.RequestID,
			CorrelationID: d.CorrelationID,
			Category:      d.Category,
			Suggestion:    d.Suggestion,
			CauseKnown:    d.CauseKnown,
			Field:         field,
		},
	}
	raw, err := json.Marshal(env)
	if err != nil {
		http.Error(w, `{"error":{"code":"internal_error","message":"internal error"}}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

// DecodeJSON enforces application/json content-type, bounded payload size, and DisallowUnknownFields.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	ct := strings.TrimSpace(r.Header.Get("Content-Type"))
	if ct != "" {
		mediaType, _, _ := strings.Cut(ct, ";")
		if !strings.EqualFold(strings.TrimSpace(mediaType), "application/json") {
			WriteError(w, http.StatusUnsupportedMediaType, "invalid_content_type", "请求 Content-Type 必须为 application/json")
			return false
		}
	} else {
		WriteError(w, http.StatusUnsupportedMediaType, "invalid_content_type", "请求缺少 Content-Type: application/json")
		return false
	}

	if r.Body == nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "请求体不能为空")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			WriteError(w, http.StatusRequestEntityTooLarge, "invalid_input", "请求体过大")
			return false
		}
		WriteError(w, http.StatusBadRequest, "invalid_json", "请求 JSON 格式无效或包含未知字段")
		return false
	}
	// Reject trailing non-whitespace tokens after the JSON object.
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		WriteError(w, http.StatusBadRequest, "invalid_json", "请求体仅允许单个 JSON 对象")
		return false
	}
	return true
}
