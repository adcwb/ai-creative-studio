package compute

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
)

func TestProbeNode_ComfyUI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/system_stats" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"devices":[{"name":"RTX 4090","vram_total":25769803776}]}`))
	}))
	defer srv.Close()

	info, err := NewProber(srv.Client()).ProbeNode(context.Background(), catalog.ComputeNode{
		NodeType:    catalog.NodeTypeComfyUI,
		EndpointURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("ProbeNode failed: %v", err)
	}
	if _, ok := info["devices"]; !ok {
		t.Fatalf("expected devices field in gpu info, got %#v", info)
	}
}
