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

func TestRejectSimulatedNodes(t *testing.T) {
	for _, body := range []string{"", `{"mode":"loopback_contract","weights_loaded":true}`, `{"status":"online","weights_loaded":false}`, `{"status":"online","supported_engines":[]}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
		_, err := NewProber(srv.Client()).ProbeNode(context.Background(), catalog.ComputeNode{EndpointURL: srv.URL})
		srv.Close()
		if err == nil {
			t.Errorf("accepted simulated node: %s", body)
		}
	}
}
