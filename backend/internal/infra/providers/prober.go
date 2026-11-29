// Package providers implements read-only provider connectivity probing and OpenAI-compatible HTTP helpers.
package providers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

// Prober performs bounded read-only HTTP checks against configured AI provider gateways.
type Prober struct {
	Client *http.Client
}

func NewProber(client *http.Client) *Prober {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	return &Prober{Client: client}
}

// ProbeProvider sends a read-only GET request to the protocol's discovery/health endpoint.
// It never logs apiKey or response secrets.
func (p *Prober) ProbeProvider(ctx context.Context, provider catalog.Provider, apiKey string) error {
	base := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if base == "" {
		return errors.New("provider base_url empty")
	}
	probeURL := base + probePathForProtocol(provider.Protocol)
	if err := netguard.ValidateOutboundEndpoint(probeURL); err != nil {
		return err
	}

	timeout := time.Duration(provider.TimeoutMS) * time.Millisecond
	if timeout <= 0 || timeout > 10*time.Second {
		timeout = 8 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, probeURL, nil)
	if err != nil {
		return fmt.Errorf("build probe request: %w", err)
	}
	if apiKey != "" {
		switch provider.Protocol {
		case catalog.ProtocolAnthropicMessages:
			req.Header.Set("x-api-key", apiKey)
			req.Header.Set("anthropic-version", "2023-06-01")
		case catalog.ProtocolGeminiNative:
			req.Header.Set("x-goog-api-key", apiKey)
		default:
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
	}

	resp, err := p.Client.Do(req)
	if err != nil {
		return fmt.Errorf("provider probe request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return fmt.Errorf("provider probe status %d", resp.StatusCode)
}

func probePathForProtocol(proto catalog.Protocol) string {
	switch proto {
	case catalog.ProtocolComfyUIHTTP:
		return "/system_stats"
	case catalog.ProtocolGeminiNative:
		return "/models"
	default:
		return "/models"
	}
}
