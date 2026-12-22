package providers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
)

func TestOpenAIImageEditAndArkAndGemini(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 1}
	imgDataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/edits":
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				t.Errorf("expected multipart/form-data, got %s", r.Header.Get("Content-Type"))
			}
			_, _ = w.Write([]byte(`{"data":[{"url":"https://cdn.example.com/edited.png"}]}`))
		case "/api/v3/images/generations":
			var p map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			if p["image"] == nil {
				t.Errorf("expected ark image conditioning field")
			}
			_, _ = w.Write([]byte(`{"data":[{"url":"https://cdn.example.com/ark.png"}]}`))
		case "/v1beta/models/gemini-2.0-flash-exp-image-generation:generateContent":
			if r.Header.Get("x-goog-api-key") != "gkey" {
				t.Errorf("missing x-goog-api-key header")
			}
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"` + base64.StdEncoding.EncodeToString(pngBytes) + `"}}]}}],"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":8,"totalTokenCount":20}}`))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	req := ImageGenRequest{Prompt: "restyle", AspectRatio: "16:9", Resolution: "1K", ReferenceURLs: []string{imgDataURI}}

	res1, err := GenerateImage(ctx, srv.Client(), catalog.Provider{BaseURL: srv.URL + "/v1", Protocol: catalog.ProtocolOpenAIChat}, "okey", "gpt-image-1", req)
	if err != nil || res1.Mode != "live_openai_image_edit" {
		t.Fatalf("openai edit res=%+v err=%v", res1, err)
	}
	res2, err := GenerateImage(ctx, srv.Client(), catalog.Provider{BaseURL: srv.URL + "/api/v3", Protocol: catalog.ProtocolArkVisual}, "akey", "doubao-seedream", req)
	if err != nil || res2.Mode != "live_ark_image" {
		t.Fatalf("ark image res=%+v err=%v", res2, err)
	}
	res3, err := GenerateImage(ctx, srv.Client(), catalog.Provider{BaseURL: srv.URL + "/v1beta", Protocol: catalog.ProtocolGeminiNative}, "gkey", "gemini-2.0-flash-exp-image-generation", req)
	if err != nil || res3.Mode != "live_gemini_image" || !strings.HasPrefix(res3.MediaURL, "data:image/png;base64,") {
		t.Fatalf("gemini image res=%+v err=%v", res3, err)
	}
}

func TestComfyUIWorkflowExecution(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 1}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/prompt":
			var body struct {
				Prompt map[string]map[string]any `json:"prompt"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Prompt["6"]["inputs"].(map[string]any)["text"] != "neon city" {
				t.Errorf("expected prompt override in CLIPTextEncode node")
			}
			_, _ = w.Write([]byte(`{"prompt_id":"pid_123"}`))
		case "/history/pid_123":
			_, _ = w.Write([]byte(`{"pid_123":{"status":{"status_str":"success","completed":true},"outputs":{"9":{"images":[{"filename":"out.png","subfolder":"","type":"output"}]}}}}`))
		case "/view":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	wf := map[string]any{
		"6": map[string]any{"class_type": "CLIPTextEncode", "inputs": map[string]any{"text": "old"}},
	}
	res, err := ExecuteComfyUIWorkflow(context.Background(), srv.Client(), catalog.Provider{
		BaseURL:   srv.URL,
		Protocol:  catalog.ProtocolComfyUIHTTP,
		TimeoutMS: 500,
	}, "", wf, ComfyUIParams{Prompt: "neon city"})
	if err != nil || res.Mode != "live_comfyui_workflow" {
		t.Fatalf("comfyui res=%+v err=%v", res, err)
	}
}

func TestMultiProviderVideosAndDashScopeTailFrame(t *testing.T) {
	const first = "https://cdn.example.com/first.png"
	const last = "https://cdn.example.com/last.png"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/services/aigc/video-generation/video-synthesis":
			var p struct {
				Input struct {
					Media []map[string]string `json:"media"`
				} `json:"input"`
			}
			_ = json.NewDecoder(r.Body).Decode(&p)
			if len(p.Input.Media) != 2 || p.Input.Media[0]["type"] != "first_frame" || p.Input.Media[1]["type"] != "last_frame" {
				t.Errorf("expected both first_frame and last_frame, got %+v", p.Input.Media)
			}
			_, _ = w.Write([]byte(`{"output":{"task_id":"ds1","task_status":"SUCCEEDED","video_url":"https://cdn.example.com/ds.mp4"}}`))
		case "/v1/videos/image2video":
			_, _ = w.Write([]byte(`{"data":{"task_id":"kl1"}}`))
		case "/v1/videos/image2video/kl1":
			_, _ = w.Write([]byte(`{"data":{"task_status":"succeed","task_result":{"videos":[{"url":"https://cdn.example.com/kl.mp4","duration":"5"}]}}}`))
		case "/v1/video_generation":
			_, _ = w.Write([]byte(`{"task_id":"mm1"}`))
		case "/v1/query/video_generation":
			_, _ = w.Write([]byte(`{"status":"Success","download_url":"https://cdn.example.com/mm.mp4"}`))
		case "/api/v3/contents/generations/tasks":
			_, _ = w.Write([]byte(`{"id":"ark1"}`))
		case "/api/v3/contents/generations/tasks/ark1":
			_, _ = w.Write([]byte(`{"status":"succeeded","content":{"video_url":"https://cdn.example.com/ark.mp4"}}`))
		default:
			t.Errorf("unexpected video path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	req := ImageGenRequest{Prompt: "camera push", AspectRatio: "16:9", ReferenceURLs: []string{first, last}}
	opts := VideoGenOptions{DurationSeconds: 5, FirstFrame: true, LastFrameURL: last}

	if res, err := GenerateProviderVideo(ctx, srv.Client(), catalog.Provider{BaseURL: srv.URL, Protocol: catalog.ProtocolOpenAIChat, TimeoutMS: 500}, "k", "wan3.0-video", req, opts); err != nil || res.MediaURL != "https://cdn.example.com/ds.mp4" {
		t.Fatalf("dashscope tail frame res=%+v err=%v", res, err)
	}
	if res, err := GenerateProviderVideo(ctx, srv.Client(), catalog.Provider{BaseURL: srv.URL + "/v1", Protocol: catalog.ProtocolKlingVideo, TimeoutMS: 500}, "k", "kling-v2", req, opts); err != nil || res.MediaURL != "https://cdn.example.com/kl.mp4" {
		t.Fatalf("kling res=%+v err=%v", res, err)
	}
	if res, err := GenerateProviderVideo(ctx, srv.Client(), catalog.Provider{BaseURL: srv.URL + "/v1", Protocol: catalog.ProtocolMinimaxVideo, TimeoutMS: 500}, "k", "video-01", req, opts); err != nil || res.MediaURL != "https://cdn.example.com/mm.mp4" {
		t.Fatalf("minimax res=%+v err=%v", res, err)
	}
	if res, err := GenerateProviderVideo(ctx, srv.Client(), catalog.Provider{BaseURL: srv.URL + "/api/v3", Protocol: catalog.ProtocolArkVisual, TimeoutMS: 500}, "k", "doubao-seedance", req, opts); err != nil || res.MediaURL != "https://cdn.example.com/ark.mp4" {
		t.Fatalf("ark video res=%+v err=%v", res, err)
	}
}

func TestAudioProvidersContracts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/audio/speech":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3fake"))
		case "/v1/audio/transcriptions":
			_, _ = w.Write([]byte(`{"text":"hello","duration":2.5,"segments":[{"id":0,"start":0,"end":2.5,"text":"hello"}]}`))
		case "/v1/audio/generations":
			_, _ = w.Write([]byte(`{"audio_url":"https://cdn.example.com/bgm.wav"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov := catalog.Provider{BaseURL: srv.URL + "/v1", Protocol: catalog.ProtocolOpenAIChat}
	ctx := context.Background()

	tts, err := GenerateOpenAISpeech(ctx, srv.Client(), prov, "k", "tts-1", "hi", "alloy", 1.2)
	if err != nil || !strings.HasPrefix(tts.MediaURL, "data:audio/mpeg;base64,") {
		t.Fatalf("tts=%+v err=%v", tts, err)
	}
	segs, err := TranscribeOpenAIAudio(ctx, srv.Client(), prov, "k", "whisper-1", []byte("ID3fake"), "a.mp3", "zh-CN")
	if err != nil || len(segs) != 1 || segs[0].EndMS != 2500 {
		t.Fatalf("asr=%+v err=%v", segs, err)
	}
	fx, err := GenerateProviderAudioFX(ctx, srv.Client(), prov, "k", "stable-audio", "bgm", "ambient", "warm pad", 5)
	if err != nil || fx.MediaURL != "https://cdn.example.com/bgm.wav" {
		t.Fatalf("fx=%+v err=%v", fx, err)
	}
}
