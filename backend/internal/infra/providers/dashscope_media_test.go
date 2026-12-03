package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
)

func TestDashScopeStudioMediaContracts(t *testing.T) {
	const image = "data:image/png;base64,cG5n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-key" {
			t.Errorf("missing authorization")
		}
		var payload struct {
			Input      map[string]any `json:"input"`
			Parameters map[string]any `json:"parameters"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		switch r.URL.Path {
		case "/api/v1/services/aigc/image2image/image-synthesis":
			if r.Header.Get("X-DashScope-Async") != "enable" || payload.Input["base_image_url"] != image || payload.Input["mask_image_url"] != image ||
				payload.Input["function"] != "description_edit_with_mask" {
				t.Errorf("wrong inpaint payload: %+v", payload)
			}
			_, _ = w.Write([]byte(`{"output":{"task_id":"edit","task_status":"SUCCEEDED","results":[{"url":"https://cdn.example.com/edit.png"}]}}`))
		case "/api/v1/services/aigc/video-generation/video-synthesis":
			if r.Header.Get("X-DashScope-Async") != "enable" || payload.Parameters["duration"] != float64(6) {
				t.Errorf("wrong video payload: %+v", payload)
			}
			media, _ := payload.Input["media"].([]any)
			if len(media) != 1 {
				t.Errorf("missing video opening frame: %+v", payload)
			} else if frame, ok := media[0].(map[string]any); !ok || frame["type"] != "first_frame" || frame["url"] != image {
				t.Errorf("wrong opening frame: %+v", media[0])
			}
			_, _ = w.Write([]byte(`{"output":{"task_id":"video","task_status":"SUCCEEDED","video_url":"https://cdn.example.com/shot.mp4"}}`))
		case "/api/v1/services/audio/tts/SpeechSynthesizer":
			if payload.Input["voice"] != "Cherry" || payload.Input["text"] != "Hello" {
				t.Errorf("wrong voice payload: %+v", payload)
			}
			_, _ = w.Write([]byte(`{"output":{"audio":{"url":"https://cdn.example.com/shot.mp3"}}}`))
		default:
			t.Errorf("unexpected provider path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	provider := catalog.Provider{BaseURL: server.URL + "/compatible-mode/v1", Protocol: catalog.ProtocolOpenAIChat}
	req := ImageGenRequest{Prompt: "test", ReferenceURLs: []string{image}, MaskData: image}
	edited, err := GenerateMaskedImage(ctx, server.Client(), provider, "fake-key", "wanx2.1-imageedit", req)
	if err != nil || edited.MediaURL != "https://cdn.example.com/edit.png" {
		t.Fatalf("edit=%+v err=%v", edited, err)
	}
	video, err := GenerateShotVideo(ctx, server.Client(), provider, "fake-key", "wan3.0-video", req, 6, true)
	if err != nil || video != "https://cdn.example.com/shot.mp4" {
		t.Fatalf("video=%s err=%v", video, err)
	}
	voice, err := GenerateShotVoice(ctx, server.Client(), provider, "fake-key", "qwen-audio-3.0-tts-plus", "Hello", "Cherry")
	if err != nil || voice != "https://cdn.example.com/shot.mp3" {
		t.Fatalf("voice=%s err=%v", voice, err)
	}
}
