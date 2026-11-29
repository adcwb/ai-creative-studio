package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/avatarapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/healthapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/avatar"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/crypto"
)

type mockAvatarStoreHTTP struct {
	mu       sync.Mutex
	profiles map[string]avatar.AvatarProfile
	jobs     map[string]avatar.AvatarJob
	lives    map[string]avatar.LiveSession
}

func newMockAvatarStoreHTTP() *mockAvatarStoreHTTP {
	return &mockAvatarStoreHTTP{
		profiles: map[string]avatar.AvatarProfile{},
		jobs:     map[string]avatar.AvatarJob{},
		lives:    map[string]avatar.LiveSession{},
	}
}

func (m *mockAvatarStoreHTTP) ListProfiles(_ context.Context, wsID string) ([]avatar.AvatarProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []avatar.AvatarProfile
	for _, p := range m.profiles {
		if p.WorkspaceID == wsID {
			out = append(out, p)
		}
	}
	return out, nil
}
func (m *mockAvatarStoreHTTP) GetProfile(_ context.Context, id string) (*avatar.AvatarProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.profiles[id]
	if !ok {
		return nil, avatar.ErrNotFound("not found")
	}
	return &p, nil
}
func (m *mockAvatarStoreHTTP) CreateProfile(_ context.Context, p avatar.AvatarProfile) (*avatar.AvatarProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.profiles[p.ID] = p
	return &p, nil
}
func (m *mockAvatarStoreHTTP) ListJobs(_ context.Context, wsID string) ([]avatar.AvatarJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []avatar.AvatarJob
	for _, j := range m.jobs {
		if j.WorkspaceID == wsID {
			out = append(out, j)
		}
	}
	return out, nil
}
func (m *mockAvatarStoreHTTP) CreateJob(_ context.Context, j avatar.AvatarJob) (*avatar.AvatarJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.jobs[j.ID] = j
	return &j, nil
}
func (m *mockAvatarStoreHTTP) ListLiveSessions(_ context.Context, wsID string) ([]avatar.LiveSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []avatar.LiveSession
	for _, l := range m.lives {
		if l.WorkspaceID == wsID {
			out = append(out, l)
		}
	}
	return out, nil
}
func (m *mockAvatarStoreHTTP) GetLiveSession(_ context.Context, id string) (*avatar.LiveSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.lives[id]
	if !ok {
		return nil, avatar.ErrNotFound("not found")
	}
	return &l, nil
}
func (m *mockAvatarStoreHTTP) CreateLiveSession(_ context.Context, s avatar.LiveSession) (*avatar.LiveSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lives[s.ID] = s
	return &s, nil
}
func (m *mockAvatarStoreHTTP) UpdateLiveSession(_ context.Context, s avatar.LiveSession) (*avatar.LiveSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lives[s.ID] = s
	return &s, nil
}

func TestPhase5AvatarAdminOnlyGateAndFullWorkflowHTTP(t *testing.T) {
	repo := newHTTPMockRepo()
	hasher, _ := crypto.NewArgon2HasherWithParams(crypto.Argon2Params{
		Memory: 4096, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32,
	})
	repo.seedSuperAdmin(t, hasher)

	regEnabled := true
	iamSvc := iamapp.NewService(repo, hasher, httpTestTokens{}, HashSessionToken, iamapp.Config{
		RegistrationEnabledOverride: &regEnabled,
		AllowedEmailDomainsOverride: []string{"corp.test"},
		SessionTTL:                  SessionCookieTTL,
	})

	avatarSvc := avatarapp.NewService(newMockAvatarStoreHTTP(), nil, httpTestTokens{})

	router := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		IAMService:     iamSvc,
		AvatarService:  avatarSvc,
		TrustedOrigins: testTrustedOrigins(t),
		SecureCookie:   false,
	})

	doJSON := func(method, path, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Origin", "http://localhost:5173")
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Regular designer gets 403 avatar_admin_required on every avatar endpoint
	reg := doJSON(http.MethodPost, "/api/v1/auth/register", `{"email":"artist@corp.test","password":"artist-secret-2026","display_name":"Artist"}`, nil, "")
	if reg.Code != 201 {
		t.Fatalf("register failed: %d", reg.Code)
	}
	var designerSess iamapp.SessionPayload
	_ = json.Unmarshal(reg.Body.Bytes(), &designerSess)
	desCookie := reg.Result().Cookies()[0]

	for _, ep := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/avatars/profiles?workspace_id=ws_1", ""},
		{http.MethodPost, "/api/v1/avatars/jobs", `{"avatar_profile_id":"av_1","script_text":"hi"}`},
		{http.MethodPost, "/api/v1/avatars/webrtc/signal", `{"avatar_profile_id":"av_1","sdp_offer":"v=0"}`},
		{http.MethodPost, "/api/v1/avatars/live", `{"avatar_profile_id":"av_1","title":"live"}`},
	} {
		body := ep.body
		if ep.method == http.MethodPost && body == "" {
			body = `{}`
		}
		rec := doJSON(ep.method, ep.path, body, desCookie, designerSess.CSRFToken)
		if rec.Code != 403 || !strings.Contains(rec.Body.String(), "avatar_admin_required") {
			t.Fatalf("designer %s %s expected 403 avatar_admin_required, got %d %s", ep.method, ep.path, rec.Code, rec.Body.String())
		}
	}

	// Super admin performs full digital human studio workflow
	login := doJSON(http.MethodPost, "/api/v1/auth/login", `{"identifier":"admin@corp.test","password":"super-admin-password-2026"}`, nil, "")
	if login.Code != 200 {
		t.Fatalf("admin login failed: %d %s", login.Code, login.Body.String())
	}
	var adminSess iamapp.SessionPayload
	_ = json.Unmarshal(login.Body.Bytes(), &adminSess)
	adminCookie := login.Result().Cookies()[0]

	recProf := doJSON(http.MethodPost, "/api/v1/avatars/profiles", `{"workspace_id":"ws_1","name":"企业首席科普官","portrait_image_url":"s3://studio/host.png","voice_id":"voice_corp_narrator","preferred_engine":"musetalk_1_5"}`, adminCookie, adminSess.CSRFToken)
	if recProf.Code != 201 {
		t.Fatalf("create profile failed: %d %s", recProf.Code, recProf.Body.String())
	}
	var prof avatar.AvatarProfile
	_ = json.Unmarshal(recProf.Body.Bytes(), &prof)

	recJob := doJSON(http.MethodPost, "/api/v1/avatars/jobs", `{"workspace_id":"ws_1","avatar_profile_id":"`+prof.ID+`","script_text":"欢迎收看私有部署安全解读。"}`, adminCookie, adminSess.CSRFToken)
	if recJob.Code != 201 || !strings.Contains(recJob.Body.String(), `"ai_watermark_applied":true`) {
		t.Fatalf("create science job failed: %d %s", recJob.Code, recJob.Body.String())
	}

	recSig := doJSON(http.MethodPost, "/api/v1/avatars/webrtc/signal", `{"avatar_profile_id":"`+prof.ID+`","sdp_offer":"v=0\r\n","barge_in_enabled":true}`, adminCookie, adminSess.CSRFToken)
	if recSig.Code != 200 || !strings.Contains(recSig.Body.String(), "silero_vad") {
		t.Fatalf("webrtc signal failed: %d %s", recSig.Code, recSig.Body.String())
	}

	recLive := doJSON(http.MethodPost, "/api/v1/avatars/live", `{"workspace_id":"ws_1","avatar_profile_id":"`+prof.ID+`","title":"私有云直播间","output_mode":"obs_clean"}`, adminCookie, adminSess.CSRFToken)
	if recLive.Code != 201 {
		t.Fatalf("start live failed: %d %s", recLive.Code, recLive.Body.String())
	}
	var live avatar.LiveSession
	_ = json.Unmarshal(recLive.Body.Bytes(), &live)

	recTakeover := doJSON(http.MethodPost, "/api/v1/avatars/live/"+live.ID+"/state", `{"state":"human_takeover"}`, adminCookie, adminSess.CSRFToken)
	if recTakeover.Code != 200 || !strings.Contains(recTakeover.Body.String(), `"human_takeover_active":true`) {
		t.Fatalf("human takeover failed: %d %s", recTakeover.Code, recTakeover.Body.String())
	}
}
