// Package compute implements GPU node health probing for ComfyUI, voice, and avatar workers.
package compute

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

// Prober checks live GPU worker endpoints over internal HTTP.
type Prober struct {
	Client *http.Client
}

func NewProber(client *http.Client) *Prober {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &Prober{Client: client}
}

// ProbeNode calls the node's health/system_stats endpoint and returns parsed GPU info metadata.
func (p *Prober) ProbeNode(ctx context.Context, node catalog.ComputeNode) (map[string]any, error) {
	base := strings.TrimRight(strings.TrimSpace(node.EndpointURL), "/")
	if base == "" {
		return nil, fmt.Errorf("compute node endpoint empty")
	}
	path := "/healthz"
	if node.NodeType == catalog.NodeTypeComfyUI {
		path = "/system_stats"
	}
	targetURL := base + path
	if err := netguard.ValidateOutboundEndpoint(targetURL); err != nil {
		return nil, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("compute node returned HTTP %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	if len(strings.TrimSpace(string(raw))) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out, nil
}
