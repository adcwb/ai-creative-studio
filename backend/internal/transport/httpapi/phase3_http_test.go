package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/audioapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/canvasapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/healthapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/canvas"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/crypto"
)

type mockCanvasStoreHTTP struct {
	mu     sync.Mutex
	boards map[string]canvas.Board
	nodes  map[string]canvas.Node
	edges  map[string]canvas.Edge
}

func newMockCanvasStoreHTTP() *mockCanvasStoreHTTP {
	return &mockCanvasStoreHTTP{
		boards: map[string]canvas.Board{},
		nodes:  map[string]canvas.Node{},
		edges:  map[string]canvas.Edge{},
	}
}
func (s *mockCanvasStoreHTTP) ListBoards(context.Context, string) ([]canvas.Board, error) {
	return nil, nil
}
func (s *mockCanvasStoreHTTP) GetBoard(_ context.Context, id string) (*canvas.Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.boards[id]
	if !ok {
		return nil, canvas.ErrNotFound("not found")
	}
	return &b, nil
}
func (s *mockCanvasStoreHTTP) CreateBoard(_ context.Context, b canvas.Board) (*canvas.Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.boards[b.ID] = b
	return &b, nil
}
func (s *mockCanvasStoreHTTP) GetBoardSnapshot(_ context.Context, id string) (*canvas.BoardSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.boards[id]
	var nodes []canvas.Node
	for _, n := range s.nodes {
		nodes = append(nodes, n)
	}
	return &canvas.BoardSnapshot{Board: b, Nodes: nodes, Edges: []canvas.Edge{}}, nil
}
func (s *mockCanvasStoreHTTP) CreateNode(_ context.Context, n canvas.Node) (*canvas.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nodes[n.ID] = n
	return &n, nil
}
func (s *mockCanvasStoreHTTP) GetNode(_ context.Context, _, nodeID string) (*canvas.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.nodes[nodeID]
	if !ok {
		return nil, canvas.ErrNotFound("not found")
	}
	return &n, nil
}
func (s *mockCanvasStoreHTTP) UpdateNode(_ context.Context, n canvas.Node) (*canvas.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nodes[n.ID] = n
	return &n, nil
}
func (s *mockCanvasStoreHTTP) DeleteNode(context.Context, string, string) error { return nil }
func (s *mockCanvasStoreHTTP) CreateEdge(_ context.Context, e canvas.Edge) (*canvas.Edge, error) {
	return &e, nil
}
func (s *mockCanvasStoreHTTP) DeleteEdge(context.Context, string, string) error { return nil }

type mockAudioStoreHTTP struct {
	mu          sync.Mutex
	voices      map[string]audio.VoiceProfile
	transcripts map[string]audio.Transcript
}

func newMockAudioStoreHTTP() *mockAudioStoreHTTP {
	return &mockAudioStoreHTTP{
		voices:      map[string]audio.VoiceProfile{},
		transcripts: map[string]audio.Transcript{},
	}
}
func (s *mockAudioStoreHTTP) ListVoices(context.Context, string, string) ([]audio.VoiceProfile, error) {
	return nil, nil
}
func (s *mockAudioStoreHTTP) GetVoice(_ context.Context, id string) (*audio.VoiceProfile, error) {
	v, ok := s.voices[id]
	if !ok {
		return nil, audio.ErrNotFound("not found")
	}
	return &v, nil
}
func (s *mockAudioStoreHTTP) CreateVoice(_ context.Context, v audio.VoiceProfile) (*audio.VoiceProfile, error) {
	s.voices[v.ID] = v
	return &v, nil
}
func (s *mockAudioStoreHTTP) DeleteVoice(context.Context, string) error { return nil }
func (s *mockAudioStoreHTTP) ListDubbingProjects(context.Context, string) ([]audio.DubbingProject, error) {
	return nil, nil
}
func (s *mockAudioStoreHTTP) GetDubbingProject(context.Context, string) (*audio.DubbingProject, error) {
	return nil, audio.ErrNotFound("not found")
}
func (s *mockAudioStoreHTTP) CreateDubbingProject(_ context.Context, p audio.DubbingProject) (*audio.DubbingProject, error) {
	return &p, nil
}
func (s *mockAudioStoreHTTP) UpdateDubbingProject(_ context.Context, p audio.DubbingProject) (*audio.DubbingProject, error) {
	return &p, nil
}
func (s *mockAudioStoreHTTP) ListTranscripts(context.Context, string) ([]audio.Transcript, error) {
	return nil, nil
}
func (s *mockAudioStoreHTTP) GetTranscript(_ context.Context, id string) (*audio.Transcript, error) {
	tr, ok := s.transcripts[id]
	if !ok {
		return nil, audio.ErrNotFound("not found")
	}
	return &tr, nil
}
func (s *mockAudioStoreHTTP) CreateTranscript(_ context.Context, tr audio.Transcript) (*audio.Transcript, error) {
	s.transcripts[tr.ID] = tr
	return &tr, nil
}
func (s *mockAudioStoreHTTP) UpdateTranscriptSegments(_ context.Context, id string, segs []audio.TranscriptSegment) (*audio.Transcript, error) {
	tr := s.transcripts[id]
	tr.Status = "ready"
	tr.Segments = segs
	s.transcripts[id] = tr
	return &tr, nil
}

type noopCanvasDisp struct{}

func (noopCanvasDisp) DispatchTask(context.Context, iam.SubjectContext, canvasapp.TaskDispatchRequest) (string, error) {
	return "tsk_canvas", nil
}

type noopAudioDisp struct{}

func (noopAudioDisp) DispatchTask(context.Context, iam.SubjectContext, audioapp.TaskDispatchRequest) (string, error) {
	return "tsk_audio", nil
}

func TestPhase3HTTPEndpoints_CanvasAndAudio(t *testing.T) {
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

	canvasSvc := canvasapp.NewService(newMockCanvasStoreHTTP(), noopCanvasDisp{}, httpTestTokens{})
	audioSvc := audioapp.NewService(newMockAudioStoreHTTP(), noopAudioDisp{}, httpTestTokens{})

	router := NewRouter(RouterConfig{
		HealthService:  healthapp.NewService("v2-test", nil),
		IAMService:     iamSvc,
		CanvasService:  canvasSvc,
		AudioService:   audioSvc,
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

	reg := doJSON(http.MethodPost, "/api/v1/auth/register", `{"email":"creator@corp.test","password":"creator-secret-2026","display_name":"Creator"}`, nil, "")
	if reg.Code != 201 {
		t.Fatalf("register failed: %d %s", reg.Code, reg.Body.String())
	}
	var sess iamapp.SessionPayload
	_ = json.Unmarshal(reg.Body.Bytes(), &sess)
	cookie := reg.Result().Cookies()[0]

	// Create canvas board & multi-model generate
	recBrd := doJSON(http.MethodPost, "/api/v1/canvas/boards", `{"workspace_id":"ws_1","title":"Poster Board"}`, cookie, sess.CSRFToken)
	if recBrd.Code != 201 {
		t.Fatalf("create board failed: %d %s", recBrd.Code, recBrd.Body.String())
	}
	var brd canvas.Board
	_ = json.Unmarshal(recBrd.Body.Bytes(), &brd)

	recGen := doJSON(http.MethodPost, "/api/v1/canvas/boards/"+brd.ID+"/generate", `{"prompt":"Luxury bottle","targets":[{"slot_code":"canvas.image_fast"},{"slot_code":"canvas.image_hq"}]}`, cookie, sess.CSRFToken)
	if recGen.Code != 201 || !strings.Contains(recGen.Body.String(), "tsk_canvas") {
		t.Fatalf("multi-model generate failed: %d %s", recGen.Code, recGen.Body.String())
	}

	// Audio clone rejects <5s -> 400
	recShort := doJSON(http.MethodPost, "/api/v1/audio/voices", `{"workspace_id":"ws_1","name":"Short","reference_audio_url":"s3://a.wav","reference_duration_sec":2}`, cookie, sess.CSRFToken)
	if recShort.Code != 400 {
		t.Fatalf("expected 400 for short reference, got %d", recShort.Code)
	}

	// Transcript + SRT export
	recTr := doJSON(http.MethodPost, "/api/v1/audio/transcripts", `{"workspace_id":"ws_1","title":"Demo","source_media_url":"s3://demo.mp4","diarization_enabled":true}`, cookie, sess.CSRFToken)
	if recTr.Code != 201 {
		t.Fatalf("create transcript failed: %d %s", recTr.Code, recTr.Body.String())
	}
	var trWrap struct {
		Transcript audio.Transcript `json:"transcript"`
	}
	_ = json.Unmarshal(recTr.Body.Bytes(), &trWrap)
	recSeg := doJSON(http.MethodPut, "/api/v1/audio/transcripts/"+trWrap.Transcript.ID+"/segments", `{"segments_json":[{"id":"s1","speaker":"Speaker 1","text":"Hello Studio","start_ms":0,"end_ms":1500}]}`, cookie, sess.CSRFToken)
	if recSeg.Code != 200 {
		t.Fatalf("update segments failed: %d %s", recSeg.Code, recSeg.Body.String())
	}
	recSRT := doJSON(http.MethodGet, "/api/v1/audio/transcripts/"+trWrap.Transcript.ID+"/export?format=srt", "", cookie, "")
	if recSRT.Code != 200 || !strings.Contains(recSRT.Body.String(), "00:00:00,000 --> 00:00:01,500") {
		t.Fatalf("export SRT failed: %d %s", recSRT.Code, recSRT.Body.String())
	}
	_ = time.Now()
}
