package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

const maxImageResponseBytes = 16 << 20 // 16 MiB (supports base64 image payloads)

// ImageGenRequest carries normalized text-to-image / image-edit inputs for upstream gateways.
type ImageGenRequest struct {
	Prompt            string
	NegativePrompt    string
	AspectRatio       string
	Resolution        string
	Seed              *int64
	ReferenceURLs     []string
	ReferenceBindings []ReferenceBinding
	MaskData          string
	PromptExtend      *bool
}

// ImageGenResult holds the generated media URL or data URI produced by an upstream provider.
type ImageGenResult struct {
	MediaURL      string
	RevisedPrompt string
	Mode          string
	Usage         *UpstreamUsage
}

func resolveImageDimensions(aspectRatio, resolution string) (int, int) {
	is2K := strings.EqualFold(strings.TrimSpace(resolution), "2k")
	switch strings.TrimSpace(aspectRatio) {
	case "16:9":
		if is2K {
			return 1920, 1080
		}
		return 1344, 768
	case "9:16":
		if is2K {
			return 1080, 1920
		}
		return 768, 1344
	case "4:3":
		if is2K {
			return 1600, 1200
		}
		return 1152, 896
	case "3:4":
		if is2K {
			return 1200, 1600
		}
		return 896, 1152
	case "2:3":
		if is2K {
			return 1088, 1632
		}
		return 896, 1344
	default: // "1:1" or fallback
		if is2K {
			return 1536, 1536
		}
		return 1024, 1024
	}
}

func shouldFallbackDashScopeMultimodal(baseURL, modelCode string, status int) bool {
	if status != http.StatusBadRequest &&
		status != http.StatusNotFound &&
		status != http.StatusMethodNotAllowed &&
		status != http.StatusNotImplemented {
		return false
	}
	lowerModel := strings.ToLower(strings.TrimSpace(modelCode))
	if strings.HasPrefix(lowerModel, "qwen-image") || strings.HasPrefix(lowerModel, "wan") {
		return true
	}
	if u, err := url.Parse(strings.TrimSpace(baseURL)); err == nil {
		host := strings.ToLower(u.Hostname())
		if strings.Contains(host, "aliyuncs.com") || strings.Contains(host, "dashscope") {
			return true
		}
	}
	return false
}

// GenerateImage invokes OpenAI-compatible /images/generations (with DashScope multimodal fallback for Bailian/Qwen/Wan).
func GenerateImage(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	req ImageGenRequest,
) (*ImageGenResult, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	if base == "" {
		return nil, errors.New("provider base_url empty")
	}
	trimmedModel := strings.TrimSpace(modelCode)
	if trimmedModel == "" {
		return nil, errors.New("model_code empty")
	}
	if strings.TrimSpace(req.Prompt) == "" {
		return nil, errors.New("image prompt empty")
	}
	if client == nil {
		client = &http.Client{Timeout: 0}
	}
	timeout := 5 * time.Minute
	if provider.TimeoutMS > 0 {
		cfg := time.Duration(provider.TimeoutMS) * time.Millisecond
		if cfg > timeout {
			timeout = cfg
		}
		if timeout > 600*time.Second {
			timeout = 600 * time.Second
		}
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req = CompileImagePromptDialect(provider.Protocol, trimmedModel, req)

	w, h := resolveImageDimensions(req.AspectRatio, req.Resolution)
	openAIEndpoint := base + "/images/generations"
	if err := netguard.ValidateOutboundEndpoint(openAIEndpoint); err != nil {
		return nil, err
	}

	openAIPayload := map[string]any{
		"model":  trimmedModel,
		"prompt": req.Prompt,
		"n":      1,
		"size":   fmt.Sprintf("%dx%d", w, h),
	}
	if strings.TrimSpace(req.NegativePrompt) != "" {
		openAIPayload["negative_prompt"] = strings.TrimSpace(req.NegativePrompt)
	}
	if req.Seed != nil {
		openAIPayload["seed"] = *req.Seed
	}

	if provider.Protocol == catalog.ProtocolGeminiNative {
		return GenerateGeminiImage(reqCtx, client, provider, apiKey, trimmedModel, req)
	}
	if provider.Protocol == catalog.ProtocolArkVisual {
		return GenerateArkImage(reqCtx, client, provider, apiKey, trimmedModel, req, w, h)
	}
	if provider.Protocol == catalog.ProtocolAutoDLComfyUI {
		return GenerateAutoDLComfyUIImage(reqCtx, client, provider, apiKey, trimmedModel, req)
	}

	var status int
	var body []byte
	var err error
	// Route Bailian/DashScope native image models directly to multimodal-generation without a wasted 400 probe.
	directDashScope := (IsDashScopeHost(base) && IsDashScopeNativeImageModel(trimmedModel)) ||
		(len(req.ReferenceURLs) > 0 && shouldFallbackDashScopeMultimodal(base, trimmedModel, http.StatusBadRequest))
	if directDashScope {
		status = http.StatusBadRequest
	} else if len(req.ReferenceURLs) > 0 {
		return GenerateOpenAIImageEdit(reqCtx, client, provider, apiKey, trimmedModel, req, w, h)
	} else {
		status, body, err = postImageJSON(reqCtx, client, openAIEndpoint, provider.Protocol, apiKey, openAIPayload)
	}
	if err != nil {
		return nil, err
	}
	if status >= 200 && status < 300 {
		res, parseErr := parseOpenAIImageResponse(body)
		if parseErr != nil {
			return nil, parseErr
		}
		return res, nil
	}

	if shouldFallbackDashScopeMultimodal(base, trimmedModel, status) {
		u, parseErr := url.Parse(base)
		if parseErr == nil && u.Scheme != "" && u.Host != "" {
			dashEndpoint := fmt.Sprintf("%s://%s/api/v1/services/aigc/multimodal-generation/generation", u.Scheme, u.Host)
			if netErr := netguard.ValidateOutboundEndpoint(dashEndpoint); netErr == nil {
				content := make([]map[string]any, 0, 1+len(req.ReferenceURLs))
				for _, ref := range req.ReferenceURLs {
					if trimmedRef := strings.TrimSpace(ref); trimmedRef != "" {
						content = append(content, map[string]any{"image": trimmedRef})
					}
				}
				content = append(content, map[string]any{"text": req.Prompt})
				params := map[string]any{
					"size":      fmt.Sprintf("%d*%d", w, h),
					"n":         1,
					"watermark": false,
				}
				if req.PromptExtend != nil {
					params["prompt_extend"] = *req.PromptExtend
				} else if len(req.ReferenceURLs) == 0 {
					params["prompt_extend"] = true
				}
				if strings.TrimSpace(req.NegativePrompt) != "" {
					params["negative_prompt"] = strings.TrimSpace(req.NegativePrompt)
				}
				if req.Seed != nil {
					params["seed"] = *req.Seed
				}
				dashPayload := map[string]any{
					"model": trimmedModel,
					"input": map[string]any{
						"messages": []map[string]any{
							{
								"role":    "user",
								"content": content,
							},
						},
					},
					"parameters": params,
				}
				dashStatus, dashBody, dashErr := postImageJSON(reqCtx, client, dashEndpoint, provider.Protocol, apiKey, dashPayload)
				if dashErr != nil {
					return nil, dashErr
				}
				if dashStatus >= 200 && dashStatus < 300 {
					return parseDashScopeImageResponse(dashBody)
				}
				return nil, fmt.Errorf("upstream dashscope image status %d: %s", dashStatus, sanitizeImageErrorSnippet(dashBody))
			}
		}
	}

	return nil, fmt.Errorf("upstream image generation status %d: %s", status, sanitizeImageErrorSnippet(body))
}

func sanitizeImageErrorSnippet(body []byte) string {
	if len(body) == 0 {
		return "empty response"
	}
	if len(body) > 240 {
		body = body[:240]
	}
	collapsed := strings.Join(strings.Fields(string(body)), " ")
	if collapsed == "" {
		return "empty response"
	}
	return collapsed
}

func postImageJSON(
	ctx context.Context,
	client *http.Client,
	targetURL string,
	proto catalog.Protocol,
	apiKey string,
	payload map[string]any,
) (int, []byte, error) {
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, fmt.Errorf("marshal image request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(rawBody))
	if err != nil {
		return 0, nil, fmt.Errorf("build image request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	applyProviderAuthHeaders(req, proto, apiKey)

	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("image generation request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxImageResponseBytes))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("read image generation response: %w", err)
	}
	return resp.StatusCode, body, nil
}

func parseOpenAIImageResponse(body []byte) (*ImageGenResult, error) {
	var decoded struct {
		Data []struct {
			URL           string `json:"url"`
			B64JSON       string `json:"b64_json"`
			RevisedPrompt string `json:"revised_prompt"`
		} `json:"data"`
		Usage json.RawMessage `json:"usage"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("parse openai image response: %w", err)
	}
	usage := ParseUpstreamUsage(decoded.Usage)
	for _, item := range decoded.Data {
		if u := strings.TrimSpace(item.URL); u != "" {
			return &ImageGenResult{
				MediaURL:      u,
				RevisedPrompt: strings.TrimSpace(item.RevisedPrompt),
				Mode:          "live_openai_images",
				Usage:         usage,
			}, nil
		}
		if b64 := strings.TrimSpace(item.B64JSON); b64 != "" {
			return &ImageGenResult{
				MediaURL:      "data:image/png;base64," + b64,
				RevisedPrompt: strings.TrimSpace(item.RevisedPrompt),
				Mode:          "live_openai_images",
				Usage:         usage,
			}, nil
		}
	}
	return nil, errors.New("openai image response missing url or b64_json")
}

func parseDashScopeImageResponse(body []byte) (*ImageGenResult, error) {
	var decoded struct {
		Output struct {
			Choices []struct {
				Message struct {
					Content []struct {
						Image string `json:"image"`
					} `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Results []struct {
				URL string `json:"url"`
			} `json:"results"`
		} `json:"output"`
		Usage json.RawMessage `json:"usage"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("parse dashscope image response: %w", err)
	}
	usage := ParseUpstreamUsage(decoded.Usage)
	for _, ch := range decoded.Output.Choices {
		for _, part := range ch.Message.Content {
			if img := strings.TrimSpace(part.Image); img != "" {
				return &ImageGenResult{
					MediaURL: img,
					Mode:     "live_dashscope_multimodal",
					Usage:    usage,
				}, nil
			}
		}
	}
	for _, res := range decoded.Output.Results {
		if u := strings.TrimSpace(res.URL); u != "" {
			return &ImageGenResult{
				MediaURL: u,
				Mode:     "live_dashscope_multimodal",
				Usage:    usage,
			}, nil
		}
	}
	return nil, errors.New("dashscope image response missing image url")
}
