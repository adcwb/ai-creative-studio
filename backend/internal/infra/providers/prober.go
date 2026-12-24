// Package providers implements read-only provider connectivity probing and OpenAI-compatible HTTP helpers.
package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

const maxDiscoveryBodyBytes = 4 << 20 // 4 MiB

// Prober performs bounded read-only HTTP checks against configured AI provider gateways.
type Prober struct {
	Client *http.Client
}

func NewProber(client *http.Client) *Prober {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &Prober{Client: client}
}

func applyProviderAuthHeaders(req *http.Request, proto catalog.Protocol, apiKey string) {
	if apiKey == "" {
		return
	}
	switch proto {
	case catalog.ProtocolAnthropicMessages:
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	case catalog.ProtocolGeminiNative:
		req.Header.Set("x-goog-api-key", apiKey)
	case catalog.ProtocolAutoDLComfyUI:
		req.Header.Set("Authorization", apiKey)
	default:
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
}

func normalizeProviderBaseURL(raw string) string {
	base := strings.TrimRight(strings.TrimSpace(raw), "/")
	for _, suffix := range []string{
		"/chat/completions",
		"/v1/messages",
		"/messages",
		"/images/generations",
	} {
		if strings.HasSuffix(base, suffix) {
			base = strings.TrimRight(strings.TrimSuffix(base, suffix), "/")
			break
		}
	}
	return base
}

func candidateModelPaths(base string, proto catalog.Protocol) []string {
	candidates := []string{base + "/models"}
	if u, err := url.Parse(base); err == nil && (u.Path == "" || u.Path == "/") {
		h := strings.ToLower(u.Hostname())
		if (strings.HasPrefix(h, "token-plan.") && strings.HasSuffix(h, ".aliyuncs.com")) ||
			h == "dashscope.aliyuncs.com" ||
			h == "dashscope-intl.aliyuncs.com" {
			candidates = append(candidates, base+"/compatible-mode/v1/models")
		}
	}
	if !strings.HasSuffix(base, "/v1") && proto != catalog.ProtocolGeminiNative {
		candidates = append(candidates, base+"/v1/models")
	}
	dedup := make([]string, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, c := range candidates {
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		dedup = append(dedup, c)
	}
	return dedup
}

func resolveProbeTimeout(timeoutMS int) time.Duration {
	timeout := time.Duration(timeoutMS) * time.Millisecond
	if timeout <= 0 {
		return 15 * time.Second
	}
	if timeout < 2*time.Second {
		return 2 * time.Second
	}
	if timeout > 60*time.Second {
		return 60 * time.Second
	}
	return timeout
}

// ProbeProvider sends a read-only GET request to the protocol's discovery/health endpoint.
// It never logs apiKey or response secrets.
func (p *Prober) ProbeProvider(ctx context.Context, provider catalog.Provider, apiKey string) error {
	base := normalizeProviderBaseURL(provider.BaseURL)
	if base == "" {
		return errors.New("provider base_url empty")
	}

	reqCtx, cancel := context.WithTimeout(ctx, resolveProbeTimeout(provider.TimeoutMS))
	defer cancel()

	var targets []string
	if provider.Protocol == catalog.ProtocolAutoDLComfyUI {
		origin, err := autoDLOrigin(base)
		if err != nil {
			return err
		}
		targets = []string{origin + autoDLWorkflowResultPrefix + "probe"}
	} else if provider.Protocol == catalog.ProtocolComfyUIHTTP {
		targets = []string{base + probePathForProtocol(provider.Protocol)}
	} else {
		targets = candidateModelPaths(base, provider.Protocol)
	}

	var lastStatus int
	for _, probeURL := range targets {
		if err := netguard.ValidateOutboundEndpoint(probeURL); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, probeURL, nil)
		if err != nil {
			return fmt.Errorf("build probe request: %w", err)
		}
		applyProviderAuthHeaders(req, provider.Protocol, apiKey)

		resp, err := p.Client.Do(req)
		if err != nil {
			return fmt.Errorf("provider probe request failed: %w", err)
		}
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		if provider.Protocol == catalog.ProtocolAutoDLComfyUI &&
			(resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusNotFound) {
			return nil
		}
		lastStatus = resp.StatusCode
		if resp.StatusCode != http.StatusNotFound {
			break
		}
	}
	return fmt.Errorf("provider probe status %d", lastStatus)
}

// DiscoverModels queries the upstream provider's read-only model listing endpoint and returns normalized models.
func (p *Prober) DiscoverModels(ctx context.Context, provider catalog.Provider, apiKey string) ([]catalog.UpstreamModel, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	if base == "" {
		return nil, errors.New("provider base_url empty")
	}

	reqCtx, cancel := context.WithTimeout(ctx, resolveProbeTimeout(provider.TimeoutMS))
	defer cancel()

	var (
		raw []catalog.UpstreamModel
		err error
	)

	switch provider.Protocol {
	case catalog.ProtocolAutoDLComfyUI:
		return curatedAutoDLModels(), nil
	case catalog.ProtocolComfyUIHTTP:
		raw, err = p.discoverComfyUIModels(reqCtx, base, provider.Protocol, apiKey)
	case catalog.ProtocolGeminiNative:
		raw, err = p.discoverEndpointModels(reqCtx, base+"/models", provider.Protocol, apiKey)
	default:
		var (
			status int
			body   []byte
			reqErr error
		)
		for _, targetURL := range candidateModelPaths(base, provider.Protocol) {
			status, body, reqErr = p.fetchJSON(reqCtx, targetURL, provider.Protocol, apiKey)
			if reqErr != nil {
				return nil, reqErr
			}
			if status != http.StatusNotFound {
				break
			}
		}
		if status < 200 || status >= 300 {
			return nil, fmt.Errorf("upstream models status %d", status)
		}
		raw, err = parseUpstreamModels(body)
	}
	if err != nil {
		return nil, err
	}
	return normalizeUpstreamModels(raw, provider.Protocol), nil
}

func (p *Prober) discoverComfyUIModels(ctx context.Context, base string, proto catalog.Protocol, apiKey string) ([]catalog.UpstreamModel, error) {
	status, body, err := p.fetchJSON(ctx, base+"/models/checkpoints", proto, apiKey)
	if err == nil && status >= 200 && status < 300 {
		if items, parseErr := parseUpstreamModels(body); parseErr == nil && len(items) > 0 {
			return items, nil
		}
	}

	status, body, err = p.fetchJSON(ctx, base+"/object_info/CheckpointLoaderSimple", proto, apiKey)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("upstream comfyui models status %d", status)
	}
	return parseComfyUIObjectInfo(body)
}

func (p *Prober) discoverEndpointModels(ctx context.Context, targetURL string, proto catalog.Protocol, apiKey string) ([]catalog.UpstreamModel, error) {
	status, body, err := p.fetchJSON(ctx, targetURL, proto, apiKey)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("upstream models status %d", status)
	}
	return parseUpstreamModels(body)
}

func (p *Prober) fetchJSON(ctx context.Context, targetURL string, proto catalog.Protocol, apiKey string) (int, []byte, error) {
	if err := netguard.ValidateOutboundEndpoint(targetURL); err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("build discovery request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	applyProviderAuthHeaders(req, proto, apiKey)

	resp, err := p.Client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("upstream discovery request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDiscoveryBodyBytes))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("read upstream discovery response: %w", err)
	}
	return resp.StatusCode, body, nil
}

func parseUpstreamModels(body []byte) ([]catalog.UpstreamModel, error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return []catalog.UpstreamModel{}, nil
	}

	var strList []string
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal(body, &strList); err == nil {
			out := make([]catalog.UpstreamModel, 0, len(strList))
			for _, id := range strList {
				out = append(out, catalog.UpstreamModel{ID: id})
			}
			return out, nil
		}
	}

	var envelope struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			Name        string `json:"name"`
			OwnedBy     string `json:"owned_by"`
		} `json:"data"`
		Models []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Model       string `json:"model"`
			DisplayName string `json:"displayName"`
			DisplayAlt  string `json:"display_name"`
			OwnedBy     string `json:"owned_by"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("parse upstream models json: %w", err)
	}

	out := make([]catalog.UpstreamModel, 0, len(envelope.Data)+len(envelope.Models))
	for _, item := range envelope.Data {
		display := firstNonEmpty(item.DisplayName, item.Name)
		out = append(out, catalog.UpstreamModel{
			ID:          item.ID,
			DisplayName: display,
			OwnedBy:     item.OwnedBy,
		})
	}
	for _, item := range envelope.Models {
		id := firstNonEmpty(item.ID, item.Name, item.Model)
		display := firstNonEmpty(item.DisplayName, item.DisplayAlt)
		out = append(out, catalog.UpstreamModel{
			ID:          id,
			DisplayName: display,
			OwnedBy:     item.OwnedBy,
		})
	}
	return out, nil
}

func parseComfyUIObjectInfo(body []byte) ([]catalog.UpstreamModel, error) {
	var payload struct {
		CheckpointLoaderSimple struct {
			Input struct {
				Required struct {
					CkptName []json.RawMessage `json:"ckpt_name"`
				} `json:"required"`
			} `json:"input"`
		} `json:"CheckpointLoaderSimple"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("parse comfyui object_info json: %w", err)
	}
	if len(payload.CheckpointLoaderSimple.Input.Required.CkptName) == 0 {
		return []catalog.UpstreamModel{}, nil
	}
	var ckpts []string
	if err := json.Unmarshal(payload.CheckpointLoaderSimple.Input.Required.CkptName[0], &ckpts); err != nil {
		return []catalog.UpstreamModel{}, nil
	}
	out := make([]catalog.UpstreamModel, 0, len(ckpts))
	for _, name := range ckpts {
		out = append(out, catalog.UpstreamModel{ID: name})
	}
	return out, nil
}

func normalizeUpstreamModels(raw []catalog.UpstreamModel, proto catalog.Protocol) []catalog.UpstreamModel {
	seen := make(map[string]struct{}, len(raw))
	out := make([]catalog.UpstreamModel, 0, len(raw))
	for _, item := range raw {
		id := strings.TrimSpace(item.ID)
		if proto == catalog.ProtocolGeminiNative {
			id = strings.TrimPrefix(id, "models/")
		}
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		display := strings.TrimSpace(item.DisplayName)
		if display == "" {
			display = id
		}
		out = append(out, catalog.UpstreamModel{
			ID:          id,
			DisplayName: display,
			OwnedBy:     strings.TrimSpace(item.OwnedBy),
		})
	}
	slices.SortFunc(out, func(a, b catalog.UpstreamModel) int {
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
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
