package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
)

func TestAutoDLComfyUIVideoMinimaxH3(t *testing.T) {
	var gotAuth string
	var gotPayload map[string]any
	pollCalls := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/api/v1/comfyui/comfyui_workflow/minimax_h3_adl_int8":
			if r.Method != http.MethodPost {
				t.Errorf("expected POST submit, got %s", r.Method)
			}
			_ = json.NewDecoder(r.Body).Decode(&gotPayload)
			_, _ = w.Write([]byte(`{"code":"Success","data":{"task_id":"adl_t1","status":"QUEUED"},"msg":""}`))
		case "/api/v1/comfyui/comfyui_workflow/result/adl_t1":
			pollCalls++
			if pollCalls == 1 {
				_, _ = w.Write([]byte(`{"code":"Success","data":{"task_id":"adl_t1","status":"RUNNING","results":[]},"msg":""}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":"Success","data":{"task_id":"adl_t1","status":"completed","results":[{"file_type":"mp4","output_type":"output","type":"video","url":"https://cdn.autodl.art/out.mp4"}]},"msg":""}`))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	seed := int64(77)
	res, err := GenerateProviderVideo(context.Background(), srv.Client(), catalog.Provider{
		BaseURL:   srv.URL + "/api/v1",
		Protocol:  catalog.ProtocolAutoDLComfyUI,
		TimeoutMS: 500,
	}, "raw_autodl_token", "minimax_h3_adl_int8", ImageGenRequest{
		Prompt:        "镜头缓缓推进，角色抬头",
		AspectRatio:   "16:9",
		Seed:          &seed,
		ReferenceURLs: []string{"https://cdn.example.com/char0.png", "https://cdn.example.com/char1.png"},
	}, VideoGenOptions{
		DurationSeconds: 8,
		FirstFrame:      true,
		DrivingAudioURL: "https://cdn.example.com/vo.mp3",
		ReferenceBindings: []ReferenceBinding{
			{Role: "character", Name: "林岚", URL: "https://cdn.example.com/char0.png"},
			{Role: "character", Name: "沈默", URL: "https://cdn.example.com/char1.png"},
			{Role: "scene", Name: "天台", URL: "https://cdn.example.com/scene.png"},
		},
	})
	if err != nil {
		t.Fatalf("GenerateProviderVideo autodl_comfyui failed: %v", err)
	}
	if res.MediaURL != "https://cdn.autodl.art/out.mp4" {
		t.Fatalf("unexpected media url: %+v", res)
	}
	if gotAuth != "raw_autodl_token" {
		t.Fatalf("expected raw Authorization token without Bearer prefix, got %q", gotAuth)
	}
	if gotPayload["resolution"] != "768p横" || gotPayload["duration"] != float64(8) || gotPayload["seed"] != float64(77) {
		t.Fatalf("unexpected payload params: %+v", gotPayload)
	}
	if gotPayload["ref_image_0"] != "https://cdn.example.com/char0.png" ||
		gotPayload["ref_image_1"] != "https://cdn.example.com/char1.png" ||
		gotPayload["ref_image_2"] != "https://cdn.example.com/scene.png" ||
		gotPayload["ref_audio_0"] != "https://cdn.example.com/vo.mp3" {
		t.Fatalf("unexpected media refs: %+v", gotPayload)
	}
}

func TestAutoDLComfyUIProbeAndStringResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "tok_123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/comfyui/comfyui_workflow/result/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	p := NewProber(srv.Client())
	prov := catalog.Provider{
		BaseURL:   srv.URL,
		Protocol:  catalog.ProtocolAutoDLComfyUI,
		TimeoutMS: 2000,
	}
	if err := p.ProbeProvider(context.Background(), prov, "tok_123"); err != nil {
		t.Fatalf("expected probe success on 404 with valid token, got %v", err)
	}
	if err := p.ProbeProvider(context.Background(), prov, "bad"); err == nil {
		t.Fatal("expected probe error on 401")
	}
	models, err := p.DiscoverModels(context.Background(), prov, "tok_123")
	if err != nil || len(models) == 0 || models[0].ID != "minimax_h3_adl_int8" {
		t.Fatalf("unexpected curated models: %+v err=%v", models, err)
	}
	if url := extractAutoDLFirstResultURL([]json.RawMessage{json.RawMessage(`"https://cdn.autodl.art/a.png"`)}); url != "https://cdn.autodl.art/a.png" {
		t.Fatalf("expected string result URL parsed, got %q", url)
	}
}

func TestAutoDLComfyUITransientPollRetry(t *testing.T) {
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/comfyui/comfyui_workflow/minimax_h3_adl_int8":
			_, _ = w.Write([]byte(`{"code":"Success","data":{"task_id":"adl_retry","status":"QUEUED"}}`))
		case "/api/v1/comfyui/comfyui_workflow/result/adl_retry":
			polls++
			if polls <= 2 {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"code":"Error","msg":"temporary gateway timeout"}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":"Success","data":{"task_id":"adl_retry","status":"SUCCESS","results":[{"url":"https://cdn.autodl.art/recovered.mp4"}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	res, err := GenerateProviderVideo(context.Background(), srv.Client(), catalog.Provider{
		BaseURL:   srv.URL,
		Protocol:  catalog.ProtocolAutoDLComfyUI,
		TimeoutMS: 500,
	}, "tok", "minimax_h3_adl_int8", ImageGenRequest{Prompt: "test retry"}, VideoGenOptions{DurationSeconds: 5})
	if err != nil || res.MediaURL != "https://cdn.autodl.art/recovered.mp4" {
		t.Fatalf("expected poll retry recovery, got res=%+v err=%v", res, err)
	}
	if polls != 3 {
		t.Fatalf("expected 3 poll attempts, got %d", polls)
	}
}
