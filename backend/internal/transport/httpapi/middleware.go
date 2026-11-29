package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/platform/deployconfig"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/diagnostics"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/tracing"
)

const (
	// SessionCookieName is the sole browser session cookie name.
	SessionCookieName = "studio_session"
	// SessionCookieTTL is the default session cookie lifetime.
	SessionCookieTTL = 12 * time.Hour
)

type diagnosticKey struct{}

type requestDiagnostic struct {
	mu       sync.Mutex
	id       string
	upstream *diagnostics.Upstream
	route    string
	span     *tracing.Span
}

type diagnosticResponse struct {
	http.ResponseWriter
	ctx    context.Context
	status int
	code   string
}

func (w *diagnosticResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *diagnosticResponse) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *diagnosticResponse) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (w *diagnosticResponse) Flush() {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func diagnosticWriter(w http.ResponseWriter) *diagnosticResponse {
	for range 32 {
		if d, ok := w.(*diagnosticResponse); ok {
			return d
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return nil
		}
		w = u.Unwrap()
	}
	return nil
}

func recordDiagnostic(w http.ResponseWriter, status int, code string) diagnostics.Detail {
	d := diagnostics.For(code, status)
	if out := diagnosticWriter(w); out != nil {
		out.code = diagnostics.SafeCode(code)
		if state, ok := out.ctx.Value(diagnosticKey{}).(*requestDiagnostic); ok {
			state.mu.Lock()
			d.RequestID = state.id
			if state.upstream != nil {
				u := *state.upstream
				d.Upstream = &u
			}
			state.mu.Unlock()
		}
		d.CorrelationID = diagnostics.Correlation(out.ctx)
		return d
	}
	d.RequestID = w.Header().Get("X-Request-ID")
	if d.RequestID == "" {
		d.RequestID = diagnostics.NewID()
		w.Header().Set("X-Request-ID", d.RequestID)
	}
	d.CorrelationID = w.Header().Get("X-Correlation-ID")
	return d
}

// WithDiagnostics attaches a server-generated request ID, validated W3C traceparent
// correlation, HTTP span tracing, security headers, and sanitized panic recovery.
func WithDiagnostics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Value(diagnosticKey{}).(*requestDiagnostic); ok {
			next.ServeHTTP(w, r)
			return
		}
		id := diagnostics.NewID()
		if id == "" {
			http.Error(w, "request identity unavailable", http.StatusServiceUnavailable)
			return
		}
		ctx := r.Context()
		if tracing.Parent(ctx) == "" {
			parent := ""
			if values := r.Header.Values("traceparent"); len(values) == 1 && tracing.ValidParent(values[0]) {
				parent = values[0]
			}
			ctx = tracing.WithParent(ctx, parent)
		}
		ctx, span := tracing.Start(ctx, "http.server", tracing.Attributes{Method: r.Method})
		defer span.End("error")

		ctx = context.WithValue(ctx, diagnosticKey{}, &requestDiagnostic{
			id:    id,
			span:  span,
			route: r.URL.Path,
		})
		r = r.WithContext(ctx)

		w.Header().Set("X-Request-ID", id)
		w.Header().Set("X-Correlation-ID", diagnostics.Correlation(ctx))
		w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID, X-Correlation-ID")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")

		out := &diagnosticResponse{ResponseWriter: w, ctx: ctx}
		start := time.Now()
		defer func() {
			if panicked := recover(); panicked != nil {
				diagnostics.Event(ctx, "http_panic", "internal_panic", id, nil)
				if out.status != 0 {
					panic(http.ErrAbortHandler)
				}
				for _, key := range []string{"Content-Length", "Content-Range", "Content-Disposition", "Location", "Set-Cookie"} {
					out.Header().Del(key)
				}
				WriteError(out, http.StatusInternalServerError, "internal_panic", "服务内部执行被中断，请保留关联编号并核对操作结果。")
			}
			status := out.status
			if status == 0 {
				status = http.StatusOK
			}
			span.HTTPStatus(status)
			switch {
			case status >= 500:
				span.End("error")
			case status >= 400:
				span.End("denied")
			default:
				span.End("ok")
			}
			if status >= 400 {
				code := out.code
				if code == "" {
					code = "internal_error"
					if status == http.StatusNotFound {
						code = "not_found"
					} else if status == http.StatusMethodNotAllowed {
						code = "method_not_allowed"
					}
				}
				d := diagnostics.For(code, status)
				level := slog.LevelWarn
				if status >= 500 {
					level = slog.LevelError
				}
				method := safeHTTPMethod(r.Method)
				state, _ := ctx.Value(diagnosticKey{}).(*requestDiagnostic)
				state.mu.Lock()
				route := state.route
				var upstream *diagnostics.Upstream
				if state.upstream != nil {
					cp := *state.upstream
					upstream = &cp
				}
				state.mu.Unlock()
				if route == "" {
					route = "unmatched"
				}
				fields := []any{
					"event", "http_error",
					"request_id", id,
					"correlation_id", diagnostics.Correlation(ctx),
					"http_method", method,
					"route", route,
					"http_status", status,
					"error_code", diagnostics.SafeCode(code),
					"category", d.Category,
					"cause_known", d.CauseKnown,
					"duration_ms", time.Since(start).Milliseconds(),
				}
				if upstream != nil {
					fields = append(fields,
						"upstream_http_status", upstream.HTTPStatus,
						"upstream_error_code", diagnostics.SafeUpstreamCode(upstream.Code),
						"upstream_request_id", diagnostics.SafeID(upstream.RequestID),
					)
				}
				slog.Log(ctx, level, "HTTP operation failed", fields...)
			}
		}()

		next.ServeHTTP(out, r)
	})
}

func safeHTTPMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions:
		return method
	default:
		return "OTHER"
	}
}

// IsMutationMethod returns true for HTTP methods that require Origin and CSRF protection.
func IsMutationMethod(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

// WithOrigin enforces an explicit Origin allowlist and rejects unauthenticated cross-site writes.
func WithOrigin(trusted map[string]bool, originErr error) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if originErr != nil || len(trusted) == 0 {
				WriteError(w, http.StatusServiceUnavailable, "trusted_origin_unconfigured", "可信前端来源未配置")
				return
			}
			originHeaders := r.Header.Values("Origin")
			if len(originHeaders) > 1 {
				WriteError(w, http.StatusForbidden, "origin_denied", "不允许多个 Origin 请求头")
				return
			}
			if len(originHeaders) == 1 {
				rawOrigin := originHeaders[0]
				if rawOrigin == "" {
					if IsMutationMethod(r.Method) {
						WriteError(w, http.StatusForbidden, "origin_required", "写操作需要 Origin")
					} else {
						WriteError(w, http.StatusForbidden, "origin_denied", "此来源未获授权")
					}
					return
				}
				normalized, err := deployconfig.CanonicalOrigin(rawOrigin)
				if err != nil || !trusted[normalized] {
					WriteError(w, http.StatusForbidden, "origin_denied", "此来源未获授权")
					return
				}
				w.Header().Set("Access-Control-Allow-Origin", normalized)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key, X-CSRF-Token")
				w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if IsMutationMethod(r.Method) && len(originHeaders) == 0 {
				WriteError(w, http.StatusForbidden, "origin_required", "写操作需要 Origin")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// VerifyCSRF performs constant-time comparison between X-CSRF-Token and the session CSRF secret.
// Duplicate X-CSRF-Token headers are rejected.
func VerifyCSRF(expectedToken string, r *http.Request) bool {
	if expectedToken == "" || r == nil {
		return false
	}
	vals := r.Header.Values("X-CSRF-Token")
	if len(vals) != 1 || vals[0] == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(vals[0]), []byte(expectedToken)) == 1
}

// WithCSRF rejects authenticated mutations missing a valid constant-time X-CSRF-Token header.
func WithCSRF(next http.Handler, lookup func(*http.Request) (expected string, authenticated bool)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if IsMutationMethod(r.Method) && lookup != nil {
			expected, authenticated := lookup(r)
			if authenticated && !VerifyCSRF(expected, r) {
				WriteError(w, http.StatusForbidden, "csrf_denied", "会话校验失败，请刷新后重试")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// SetSessionCookie writes the studio_session HttpOnly cookie with strict security defaults.
func SetSessionCookie(w http.ResponseWriter, rawToken string, secure bool, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(SessionCookieTTL.Seconds()),
		Expires:  expiresAt,
	})
}

// ClearSessionCookie expires the studio_session cookie immediately.
func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
	})
}

// HashSessionToken returns the SHA-256 hex digest of a raw session token for storage.
func HashSessionToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
