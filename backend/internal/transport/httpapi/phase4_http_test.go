package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/dramaapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/editorapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/healthapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/drama"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/crypto"
)

type mockDramaStoreHTTP struct {
	mu       sync.Mutex
	series   map[string]drama.Series
	assets   map[string]map[string]drama.BibleAsset
	episodes map[string]drama.Episode
	shots    map[string]map[string]drama.Shot
}

func newMockDramaStoreHTTP() *mockDramaStoreHTTP {
	return &mockDramaStoreHTTP{
		series:   map[string]drama.Series{},
		assets:   map[string]map[string]drama.BibleAsset{},
		episodes: map[string]drama.Episode{},
		shots:    map[string]map[string]drama.Shot{},
	}
}
func (m *mockDramaStoreHTTP) ListSeries(_ context.Context, wsID string) ([]drama.Series, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []drama.Series
	for _, s := range m.series {
		if s.WorkspaceID == wsID {
			out = append(out, s)
		}
	}
	return out, nil
}
func (m *mockDramaStoreHTTP) GetSeries(_ context.Context, id string) (*drama.Series, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.series[id]
	if !ok {
		return nil, drama.ErrNotFound("not found")
	}
	return &s, nil
}
func (m *mockDramaStoreHTTP) CreateSeries(_ context.Context, s drama.Series) (*drama.Series, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.series[s.ID] = s
	return &s, nil
}
func (m *mockDramaStoreHTTP) UpdateSeries(_ context.Context, s drama.Series) (*drama.Series, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.series[s.ID]; !ok {
		return nil, drama.ErrNotFound("not found")
	}
	m.series[s.ID] = s
	return &s, nil
}
func (m *mockDramaStoreHTTP) ListAssets(_ context.Context, sid string) ([]drama.BibleAsset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []drama.BibleAsset
	for _, a := range m.assets[sid] {
		out = append(out, a)
	}
	return out, nil
}
func (m *mockDramaStoreHTTP) GetAsset(_ context.Context, sid, aid string) (*drama.BibleAsset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.assets[sid][aid]
	if !ok {
		return nil, drama.ErrNotFound("not found")
	}
	return &a, nil
}
func (m *mockDramaStoreHTTP) UpsertAsset(_ context.Context, a drama.BibleAsset) (*drama.BibleAsset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.assets[a.SeriesID] == nil {
		m.assets[a.SeriesID] = map[string]drama.BibleAsset{}
	}
	m.assets[a.SeriesID][a.ID] = a
	return &a, nil
}
func (m *mockDramaStoreHTTP) ListEpisodes(_ context.Context, sid string) ([]drama.Episode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []drama.Episode
	for _, ep := range m.episodes {
		if ep.SeriesID == sid {
			out = append(out, ep)
		}
	}
	return out, nil
}
func (m *mockDramaStoreHTTP) GetEpisode(_ context.Context, eid string) (*drama.Episode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ep, ok := m.episodes[eid]
	if !ok {
		return nil, drama.ErrNotFound("not found")
	}
	return &ep, nil
}
func (m *mockDramaStoreHTTP) CreateEpisode(_ context.Context, ep drama.Episode) (*drama.Episode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.episodes[ep.ID] = ep
	return &ep, nil
}
func (m *mockDramaStoreHTTP) ListShots(_ context.Context, eid string) ([]drama.Shot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []drama.Shot
	for _, sh := range m.shots[eid] {
		out = append(out, sh)
	}
	return out, nil
}
func (m *mockDramaStoreHTTP) GetShot(_ context.Context, eid, shid string) (*drama.Shot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sh, ok := m.shots[eid][shid]
	if !ok {
		return nil, drama.ErrNotFound("not found")
	}
	return &sh, nil
}
func (m *mockDramaStoreHTTP) UpsertShot(_ context.Context, sh drama.Shot) (*drama.Shot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.shots[sh.EpisodeID] == nil {
		m.shots[sh.EpisodeID] = map[string]drama.Shot{}
	}
	m.shots[sh.EpisodeID][sh.ID] = sh
	return &sh, nil
}

type mockEditorStoreHTTP struct {
	mu       sync.Mutex
	projects map[string]editor.Project
}

func newMockEditorStoreHTTP() *mockEditorStoreHTTP {
	return &mockEditorStoreHTTP{projects: map[string]editor.Project{}}
}
func (m *mockEditorStoreHTTP) ListProjects(_ context.Context, wsID string) ([]editor.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []editor.Project
	for _, p := range m.projects {
		if p.WorkspaceID == wsID {
			out = append(out, p)
		}
	}
	return out, nil
}
func (m *mockEditorStoreHTTP) GetProject(_ context.Context, id string) (*editor.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.projects[id]
	if !ok {
		return nil, editor.ErrNotFound("not found")
	}
	return &p, nil
}
func (m *mockEditorStoreHTTP) CreateProject(_ context.Context, p editor.Project) (*editor.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.projects[p.ID] = p
	return &p, nil
}
func (m *mockEditorStoreHTTP) UpdateProject(_ context.Context, p editor.Project) (*editor.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.projects[p.ID] = p
	return &p, nil
}
func (m *mockEditorStoreHTTP) DeleteProject(_ context.Context, projectID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.projects[projectID]; !ok {
		return editor.ErrNotFound("not found")
	}
	delete(m.projects, projectID)
	return nil
}

type stubZipExporter struct{}

func (stubZipExporter) BuildZip(_ context.Context, p editor.Project) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w1, _ := zw.Create("draft_content.json")
	_, _ = w1.Write([]byte(`{"id":"` + p.ID + `"}`))
	w2, _ := zw.Create("draft_meta_info.json")
	_, _ = w2.Write([]byte(`{"draft_id":"` + p.ID + `"}`))
	_ = zw.Close()
	return buf.Bytes(), nil
}

type httpDramaEditorBridge struct{ svc *editorapp.Service }

func (b httpDramaEditorBridge) ImportDramaEpisode(ctx context.Context, actor iam.SubjectContext, wsID, title string, clips []drama.PushTimelineClip) (string, error) {
	in := make([]editorapp.DramaClipImport, 0, len(clips))
	for _, c := range clips {
		in = append(in, editorapp.DramaClipImport{
			ShotID:      c.ShotID,
			Title:       c.Title,
			MediaURL:    c.MediaURL,
			DurationMS:  c.DurationMS,
			Dialogue:    c.Dialogue,
			VoiceID:     c.VoiceID,
			AspectRatio: c.AspectRatio,
		})
	}
	p, err := b.svc.ImportFromDrama(ctx, actor, wsID, title, in)
	if err != nil {
		return "", err
	}
	return p.ID, nil
}

func TestPhase4DramaPushToEditorAndJianYingZipHTTP(t *testing.T) {
	repo := newHTTPMockRepo()
	desRole := repo.roles[iam.RoleDesignerID]
	desRole.Permissions = append(desRole.Permissions, "project:workspace:read", "project:workspace:write")
	repo.roles[iam.RoleDesignerID] = desRole
	hasher, _ := crypto.NewArgon2HasherWithParams(crypto.Argon2Params{
		Memory: 4096, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32,
	})
	regEnabled := true
	iamSvc := iamapp.NewService(repo, hasher, httpTestTokens{}, HashSessionToken, iamapp.Config{
		RegistrationEnabledOverride: &regEnabled,
		AllowedEmailDomainsOverride: []string{"corp.test"},
		SessionTTL:                  SessionCookieTTL,
	})

	editorSvc := editorapp.NewService(newMockEditorStoreHTTP(), stubZipExporter{}, nil, httpTestTokens{})
	dramaSvc := dramaapp.NewService(newMockDramaStoreHTTP(), nil, httpDramaEditorBridge{svc: editorSvc}, httpTestTokens{})

	router := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		IAMService:     iamSvc,
		DramaService:   dramaSvc,
		EditorService:  editorSvc,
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

	reg := doJSON(http.MethodPost, "/api/v1/auth/register", `{"email":"director@corp.test","password":"director-secret-2026","display_name":"Director"}`, nil, "")
	if reg.Code != 201 {
		t.Fatalf("register failed: %d", reg.Code)
	}
	var sess iamapp.SessionPayload
	_ = json.Unmarshal(reg.Body.Bytes(), &sess)
	cookie := reg.Result().Cookies()[0]

	recSer := doJSON(http.MethodPost, "/api/v1/drama/series", `{"workspace_id":"ws_1","title":"星际科普"}`, cookie, sess.CSRFToken)
	if recSer.Code != 201 {
		t.Fatalf("create series failed: %d %s", recSer.Code, recSer.Body.String())
	}
	var ser drama.Series
	_ = json.Unmarshal(recSer.Body.Bytes(), &ser)

	recEp := doJSON(http.MethodPost, "/api/v1/drama/series/"+ser.ID+"/episodes", `{"episode_number":1,"title":"第1集","script_text":"林岚：欢迎来到空间站。"}`, cookie, sess.CSRFToken)
	if recEp.Code != 201 {
		t.Fatalf("create episode failed: %d %s", recEp.Code, recEp.Body.String())
	}

	recGen := doJSON(http.MethodPost, "/api/v1/drama/series/"+ser.ID+"/generate-script", `{"scene_idea":"AI摄影棚极速部署","auto_storyboard":true}`, cookie, sess.CSRFToken)
	if recGen.Code != 201 {
		t.Fatalf("generate-script failed: %d %s", recGen.Code, recGen.Body.String())
	}
	var ep drama.Episode
	_ = json.Unmarshal(recEp.Body.Bytes(), &ep)

	recShot := doJSON(http.MethodPut, "/api/v1/drama/episodes/"+ep.ID+"/shots", `{"sequence_no":1,"source_paragraph_id":"para_1","title":"开场镜头","ten_elements_json":{"shot_size":"中景","subject_action":"走进观测舱","dialogue":"欢迎来到空间站。","duration_sec":4,"aspect_ratio":"16:9"}}`, cookie, sess.CSRFToken)
	if recShot.Code != 200 {
		t.Fatalf("upsert shot failed: %d %s", recShot.Code, recShot.Body.String())
	}

	recPush := doJSON(http.MethodPost, "/api/v1/drama/episodes/"+ep.ID+"/push-editor", `{}`, cookie, sess.CSRFToken)
	if recPush.Code != 201 {
		t.Fatalf("push to editor failed: %d %s", recPush.Code, recPush.Body.String())
	}
	var pushRes struct {
		EditorProjectID string `json:"editor_project_id"`
	}
	_ = json.Unmarshal(recPush.Body.Bytes(), &pushRes)

	recZip := doJSON(http.MethodGet, "/api/v1/editor/projects/"+pushRes.EditorProjectID+"/export/jianying", "", cookie, "")
	if recZip.Code != 200 || recZip.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("jianying export failed: %d %s", recZip.Code, recZip.Header().Get("Content-Type"))
	}
	zr, err := zip.NewReader(bytes.NewReader(recZip.Body.Bytes()), int64(recZip.Body.Len()))
	if err != nil || len(zr.File) < 2 {
		t.Fatalf("expected valid zip archive, err=%v len=%d", err, recZip.Body.Len())
	}

	recDel := doJSON(http.MethodDelete, "/api/v1/editor/projects/"+pushRes.EditorProjectID, "", cookie, sess.CSRFToken)
	if recDel.Code != 200 {
		t.Fatalf("delete editor project failed: %d %s", recDel.Code, recDel.Body.String())
	}
	recGetAfter := doJSON(http.MethodGet, "/api/v1/editor/projects/"+pushRes.EditorProjectID, "", cookie, "")
	if recGetAfter.Code != 404 {
		t.Fatalf("expected 404 after deleting editor project, got %d %s", recGetAfter.Code, recGetAfter.Body.String())
	}
}
