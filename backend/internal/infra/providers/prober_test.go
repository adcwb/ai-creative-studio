package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
)

func TestProbeProvider(t *testing.T) {
	var seenAuth string
	var seenPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		seenPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()

	prober := NewProber(srv.Client())
	err := prober.ProbeProvider(context.Background(), catalog.Provider{
		Protocol:  catalog.ProtocolOpenAIChat,
		BaseURL:   srv.URL,
		TimeoutMS: 2000,
	}, "secret-key")
	if err != nil {
		t.Fatalf("expected probe success, got %v", err)
	}
	if seenPath != "/models" || seenAuth != "Bearer secret-key" {
		t.Fatalf("unexpected probe request path=%s auth=%s", seenPath, seenAuth)
	}
}

func TestDiscoverModelsOpenAIAndFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			if r.Header.Get("Authorization") != "Bearer openai-key" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o","owned_by":"openai"},{"id":"gpt-4o-mini","owned_by":"openai"},{"id":"gpt-4o","owned_by":"dup"},{"id":" "}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prober := NewProber(srv.Client())
	models, err := prober.DiscoverModels(context.Background(), catalog.Provider{
		Protocol:  catalog.ProtocolOpenAIChat,
		BaseURL:   srv.URL,
		TimeoutMS: 2000,
	}, "openai-key")
	if err != nil {
		t.Fatalf("expected OpenAI discovery with /v1/models fallback to succeed, got %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("expected 2 deduplicated models, got %d (%+v)", len(models), models)
	}
	if models[0].ID != "gpt-4o" || models[0].DisplayName != "gpt-4o" || models[1].ID != "gpt-4o-mini" {
		t.Fatalf("unexpected normalized models: %+v", models)
	}
}

func TestDiscoverModelsAnthropicAndGemini(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/anthropic/models" {
			if r.Header.Get("x-api-key") != "ant-key" || r.Header.Get("anthropic-version") != "2023-06-01" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"claude-sonnet-4-5","display_name":"Claude Sonnet 4.5"}]}`))
			return
		}
		if r.URL.Path == "/gemini/models" {
			if r.Header.Get("x-goog-api-key") != "gem-key" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"models":[{"name":"models/gemini-2.5-pro","displayName":"Gemini 2.5 Pro"},{"name":"models/gemini-2.5-flash"}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	prober := NewProber(srv.Client())
	antModels, err := prober.DiscoverModels(context.Background(), catalog.Provider{
		Protocol: catalog.ProtocolAnthropicMessages,
		BaseURL:  srv.URL + "/anthropic",
	}, "ant-key")
	if err != nil || len(antModels) != 1 || antModels[0].DisplayName != "Claude Sonnet 4.5" {
		t.Fatalf("unexpected anthropic discovery result: %+v err=%v", antModels, err)
	}

	gemModels, err := prober.DiscoverModels(context.Background(), catalog.Provider{
		Protocol: catalog.ProtocolGeminiNative,
		BaseURL:  srv.URL + "/gemini",
	}, "gem-key")
	if err != nil || len(gemModels) != 2 {
		t.Fatalf("unexpected gemini discovery result: %+v err=%v", gemModels, err)
	}
	if gemModels[0].ID != "gemini-2.5-flash" || gemModels[1].ID != "gemini-2.5-pro" || gemModels[1].DisplayName != "Gemini 2.5 Pro" {
		t.Fatalf("unexpected gemini normalized models: %+v", gemModels)
	}
}

func TestDiscoverModelsComfyUIAndErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/direct/models/checkpoints":
			_, _ = w.Write([]byte(`["flux1-dev.safetensors","sd_xl_base_1.0.safetensors"]`))
		case "/obj/models/checkpoints":
			w.WriteHeader(http.StatusNotFound)
		case "/obj/object_info/CheckpointLoaderSimple":
			_, _ = w.Write([]byte(`{"CheckpointLoaderSimple":{"input":{"required":{"ckpt_name":[["animagine.safetensors","flux-pro.safetensors"]]}}}}`))
		case "/err/models":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prober := NewProber(srv.Client())
	directModels, err := prober.DiscoverModels(context.Background(), catalog.Provider{
		Protocol: catalog.ProtocolComfyUIHTTP,
		BaseURL:  srv.URL + "/direct",
	}, "")
	if err != nil || len(directModels) != 2 || directModels[0].ID != "flux1-dev.safetensors" {
		t.Fatalf("unexpected comfyui direct models: %+v err=%v", directModels, err)
	}

	objModels, err := prober.DiscoverModels(context.Background(), catalog.Provider{
		Protocol: catalog.ProtocolComfyUIHTTP,
		BaseURL:  srv.URL + "/obj",
	}, "")
	if err != nil || len(objModels) != 2 || objModels[0].ID != "animagine.safetensors" {
		t.Fatalf("unexpected comfyui object_info fallback models: %+v err=%v", objModels, err)
	}

	if _, err := prober.DiscoverModels(context.Background(), catalog.Provider{
		Protocol: catalog.ProtocolOpenAIChat,
		BaseURL:  srv.URL + "/err",
	}, "bad-key"); err == nil {
		t.Fatal("expected error for 401 response")
	}
}
