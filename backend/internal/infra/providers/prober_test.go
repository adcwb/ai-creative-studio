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
