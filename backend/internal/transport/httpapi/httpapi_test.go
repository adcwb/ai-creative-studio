package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/healthapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/shared"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/deployconfig"
)

type stubDBPinger struct {
	err error
}

func (p stubDBPinger) Ping(context.Context) error {
	return p.err
}

func testTrustedOrigins(t *testing.T) map[string]bool {
	t.Helper()
	origins, err := deployconfig.TrustedOrigins("http://localhost:5173", []string{"https://studio.corp.test"})
	if err != nil {
		t.Fatal(err)
	}
	return origins
}

func TestHealthzEndpointStates(t *testing.T) {
	origins := testTrustedOrigins(t)

	// Unconfigured DB
	h := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2.0.0-test", nil),
		TrustedOrigins: origins,
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing X-Request-ID header")
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing security response headers")
	}
	var report shared.HealthReport
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Status != "ok" || report.Version != "v2.0.0-test" || report.DB != "unconfigured" {
		t.Fatalf("unexpected unconfigured health report: %+v", report)
	}

	// Healthy DB
	hOK := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2.0.0-test", stubDBPinger{}),
		TrustedOrigins: origins,
	})
	recOK := httptest.NewRecorder()
	hOK.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil))
	if err := json.Unmarshal(recOK.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Status != "ok" || report.DB != "ok" {
		t.Fatalf("unexpected healthy report: %+v", report)
	}

	// Degraded DB
	hDown := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2.0.0-test", stubDBPinger{err: errors.New("dial refused")}),
		TrustedOrigins: origins,
	})
	recDown := httptest.NewRecorder()
	hDown.ServeHTTP(recDown, httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil))
	if recDown.Code != http.StatusOK {
		t.Fatalf("expected 200 degraded healthz, got %d", recDown.Code)
	}
	if err := json.Unmarshal(recDown.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Status != "degraded" || report.DB != "unavailable" {
		t.Fatalf("unexpected degraded report: %+v", report)
	}
}

func TestDiagnosticsTraceparentAndPanicRecovery(t *testing.T) {
	validTP := "00-1234567890abcdef1234567890abcdef-1234567890abcdef-01"
	h := WithDiagnostics(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panic" {
			panic("secret-dsn-and-stack-leak")
		}
		WriteFieldError(w, http.StatusBadRequest, "unregistered_internal_leak", "bad input", "email")
	}))

	// Valid traceparent propagates correlation_id
	req := httptest.NewRequest(http.MethodGet, "/err", nil)
	req.Header.Set("traceparent", validTP)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	if got := rec.Header().Get("X-Correlation-ID"); got != "1234567890abcdef1234567890abcdef" {
		t.Fatalf("unexpected correlation id: %q", got)
	}
	var env ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Error.Code != "internal_error" {
		t.Fatalf("unregistered code should fallback to internal_error, got %q", env.Error.Code)
	}
	if env.Error.Field != "email" || env.Error.RequestID == "" || env.Error.CorrelationID == "" {
		t.Fatalf("incomplete error envelope: %+v", env.Error)
	}

	// Multiple traceparent headers must be ignored
	reqMulti := httptest.NewRequest(http.MethodGet, "/err", nil)
	reqMulti.Header.Add("traceparent", validTP)
	reqMulti.Header.Add("traceparent", validTP)
	recMulti := httptest.NewRecorder()
	h.ServeHTTP(recMulti, reqMulti)
	if recMulti.Header().Get("X-Correlation-ID") == "1234567890abcdef1234567890abcdef" {
		t.Fatal("multiple traceparent headers should not be trusted")
	}

	// Panic recovery returns 500 internal_panic without leaking panic value
	reqPanic := httptest.NewRequest(http.MethodGet, "/panic", nil)
	recPanic := httptest.NewRecorder()
	h.ServeHTTP(recPanic, reqPanic)
	if recPanic.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on panic, got %d", recPanic.Code)
	}
	if strings.Contains(recPanic.Body.String(), "secret-dsn") {
		t.Fatal("panic value leaked in HTTP response")
	}
	if err := json.Unmarshal(recPanic.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Error.Code != "internal_panic" || env.Error.Category != "interrupted" {
		t.Fatalf("unexpected panic envelope: %+v", env.Error)
	}
}

func TestOriginMiddlewareAllowlistAndPreflight(t *testing.T) {
	origins := testTrustedOrigins(t)
	h := WithDiagnostics(WithOrigin(origins, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})))

	// Mutation without Origin -> permitted with wildcard ACAO
	recMissing := httptest.NewRecorder()
	h.ServeHTTP(recMissing, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil))
	if recMissing.Code != http.StatusOK {
		t.Fatalf("expected 200 without Origin, got %d", recMissing.Code)
	}
	if recMissing.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("expected wildcard ACAO without Origin, got %q", recMissing.Header().Get("Access-Control-Allow-Origin"))
	}

	// Any external or localhost Origin -> allowed and echoed with Credentials=true
	for _, origin := range []string{"https://any.example.com", "https://studio.corp.test", "http://localhost:5173"} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("origin %q should be allowed with 200, got %d", origin, rec.Code)
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != origin {
			t.Fatalf("origin %q expected echoed ACAO, got %q", origin, rec.Header().Get("Access-Control-Allow-Origin"))
		}
		if rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
			t.Fatalf("origin %q missing Access-Control-Allow-Credentials: true", origin)
		}
		if rec.Header().Get("Vary") != "Origin" {
			t.Fatalf("origin %q missing Vary: Origin", origin)
		}
	}

	// Preflight OPTIONS -> 204 + echoed Access-Control-Request-Headers
	reqPreflight := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	reqPreflight.Header.Set("Origin", "https://arbitrary.panel.local:8443")
	reqPreflight.Header.Set("Access-Control-Request-Headers", "Content-Type, X-CSRF-Token, X-Custom-Header")
	recPreflight := httptest.NewRecorder()
	h.ServeHTTP(recPreflight, reqPreflight)
	if recPreflight.Code != http.StatusNoContent {
		t.Fatalf("expected 204 preflight, got %d", recPreflight.Code)
	}
	if recPreflight.Header().Get("Access-Control-Allow-Origin") != "https://arbitrary.panel.local:8443" {
		t.Fatalf("unexpected ACAO header: %q", recPreflight.Header().Get("Access-Control-Allow-Origin"))
	}
	if recPreflight.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatal("missing Access-Control-Allow-Credentials: true")
	}
	if recPreflight.Header().Get("Access-Control-Allow-Headers") != "Content-Type, X-CSRF-Token, X-Custom-Header" {
		t.Fatalf("unexpected ACAH header: %q", recPreflight.Header().Get("Access-Control-Allow-Headers"))
	}
	if recPreflight.Header().Get("Vary") != "Origin" {
		t.Fatal("missing Vary: Origin")
	}

	// Unconfigured origin list still passes requests cleanly
	hUnconf := WithDiagnostics(WithOrigin(nil, errors.New("missing"))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))
	recUnconf := httptest.NewRecorder()
	hUnconf.ServeHTTP(recUnconf, httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil))
	if recUnconf.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recUnconf.Code)
	}
}

func TestCSRFAndSessionCookieHelpers(t *testing.T) {
	h := WithDiagnostics(WithCSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}), func(r *http.Request) (string, bool) {
		return "csrf-secret-token-123", true
	}))

	// Missing X-CSRF-Token on mutation -> 403 csrf_denied
	recFail := httptest.NewRecorder()
	h.ServeHTTP(recFail, httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil))
	if recFail.Code != http.StatusForbidden {
		t.Fatalf("expected 403 csrf_denied, got %d", recFail.Code)
	}
	var env ErrorEnvelope
	_ = json.Unmarshal(recFail.Body.Bytes(), &env)
	if env.Error.Code != "csrf_denied" {
		t.Fatalf("expected csrf_denied, got %q", env.Error.Code)
	}

	// Valid X-CSRF-Token -> 200
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqOK.Header.Set("X-CSRF-Token", "csrf-secret-token-123")
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid CSRF token, got %d", recOK.Code)
	}

	// GET bypasses CSRF
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil))
	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET without CSRF header, got %d", recGet.Code)
	}

	// Cookie flags: Secure=true default & Secure=false opt-out
	recCookieSecure := httptest.NewRecorder()
	SetSessionCookie(recCookieSecure, "raw-token-abc", true, time.Now().Add(SessionCookieTTL))
	cookies := recCookieSecure.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}
	c := cookies[0]
	if c.Name != SessionCookieName || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Fatalf("unexpected secure cookie attributes: %+v", c)
	}

	recCookieInsecure := httptest.NewRecorder()
	SetSessionCookie(recCookieInsecure, "raw-token-abc", false, time.Now().Add(SessionCookieTTL))
	if recCookieInsecure.Result().Cookies()[0].Secure {
		t.Fatal("expected Secure=false when explicitly disabled")
	}

	recClear := httptest.NewRecorder()
	ClearSessionCookie(recClear, true)
	cleared := recClear.Result().Cookies()[0]
	if cleared.MaxAge != -1 || cleared.Value != "" || !cleared.HttpOnly || !cleared.Secure {
		t.Fatalf("unexpected cleared cookie attributes: %+v", cleared)
	}

	if h1, h2 := HashSessionToken("abc"), HashSessionToken("abc"); h1 == "abc" || len(h1) != 64 || h1 != h2 {
		t.Fatalf("unexpected HashSessionToken output: %q", h1)
	}
}

func TestDecodeJSONStrictness(t *testing.T) {
	h := WithDiagnostics(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if !DecodeJSON(w, r, &body) {
			return
		}
		WriteJSON(w, http.StatusOK, body)
	}))

	// Missing Content-Type -> 415
	recCT := httptest.NewRecorder()
	h.ServeHTTP(recCT, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"}`)))
	if recCT.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415, got %d", recCT.Code)
	}

	// Unknown field -> 400 invalid_json
	reqUnknown := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a","extra":1}`))
	reqUnknown.Header.Set("Content-Type", "application/json")
	recUnknown := httptest.NewRecorder()
	h.ServeHTTP(recUnknown, reqUnknown)
	if recUnknown.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown field, got %d", recUnknown.Code)
	}

	// Valid JSON -> 200
	reqOK := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"studio"}`))
	reqOK.Header.Set("Content-Type", "application/json; charset=utf-8")
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recOK.Code)
	}
}
