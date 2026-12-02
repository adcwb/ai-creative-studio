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

func TestGenerateImageOpenAIURLAndB64(t *testing.T) {
	t.Run("url response", func(t *testing.T) {
		var gotSize string
		var gotModel string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/images/generations" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotSize, _ = body["size"].(string)
			gotModel, _ = body["model"].(string)
			_, _ = w.Write([]byte(`{"data":[{"url":"https://img.example.com/out.png","revised_prompt":"cinematic studio shot"}]}`))
		}))
		defer srv.Close()

		res, err := GenerateImage(context.Background(), srv.Client(), catalog.Provider{
			Protocol: catalog.ProtocolOpenAIChat,
			BaseURL:  srv.URL + "/v1",
		}, "sk-test", "flux-dev", ImageGenRequest{
			Prompt:      "industrial titanium headphone",
			AspectRatio: "16:9",
			Resolution:  "2k",
		})
		if err != nil {
			t.Fatalf("GenerateImage failed: %v", err)
		}
		if gotModel != "flux-dev" || gotSize != "1920x1080" {
			t.Fatalf("unexpected model=%q size=%q", gotModel, gotSize)
		}
		if res.MediaURL != "https://img.example.com/out.png" || res.Mode != "live_openai_images" {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("b64 response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"data":[{"b64_json":"iVBORw0KGgo="}]}`))
		}))
		defer srv.Close()

		res, err := GenerateImage(context.Background(), srv.Client(), catalog.Provider{
			Protocol: catalog.ProtocolOpenAIChat,
			BaseURL:  srv.URL + "/v1",
		}, "sk-test", "gpt-image-1", ImageGenRequest{
			Prompt: "minimal geometric poster",
		})
		if err != nil {
			t.Fatalf("GenerateImage b64 failed: %v", err)
		}
		if !strings.HasPrefix(res.MediaURL, "data:image/png;base64,iVBORw0KGgo=") {
			t.Fatalf("unexpected b64 data URL: %q", res.MediaURL)
		}
	})
}

func TestGenerateImageDashScopeMultimodalFallback(t *testing.T) {
	var hitDashScope bool
	var dashModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/compatible-mode/v1/images/generations":
			w.WriteHeader(http.StatusNotFound)
		case "/api/v1/services/aigc/multimodal-generation/generation":
			hitDashScope = true
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			dashModel, _ = body["model"].(string)
			_, _ = w.Write([]byte(`{"output":{"choices":[{"message":{"content":[{"image":"https://oss.example.com/wan27-out.png"}]}}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	res, err := GenerateImage(context.Background(), srv.Client(), catalog.Provider{
		Protocol: catalog.ProtocolOpenAIChat,
		BaseURL:  srv.URL + "/compatible-mode/v1",
	}, "sk-sp-test", "wan2.7-image-pro", ImageGenRequest{
		Prompt:      "当代美术馆建筑摄影",
		AspectRatio: "16:9",
		Resolution:  "1k",
	})
	if err != nil {
		t.Fatalf("DashScope multimodal fallback failed: %v", err)
	}
	if !hitDashScope || dashModel != "wan2.7-image-pro" {
		t.Fatalf("expected DashScope multimodal endpoint with wan2.7-image-pro, got hit=%v model=%q", hitDashScope, dashModel)
	}
	if res.MediaURL != "https://oss.example.com/wan27-out.png" || res.Mode != "live_dashscope_multimodal" {
		t.Fatalf("unexpected DashScope result: %+v", res)
	}
}
