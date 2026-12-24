package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
)

const (
	autoDLWorkflowSubmitPrefix = "/api/v1/comfyui/comfyui_workflow/"
	autoDLWorkflowResultPrefix = "/api/v1/comfyui/comfyui_workflow/result/"
)

// autoDLOrigin normalizes any AutoDL.Art base URL (e.g. https://www.autodl.art or https://autodl.art/api/v1)
// down to scheme://host so workflow endpoints never double-append paths.
func autoDLOrigin(rawBase string) (string, error) {
	trimmed := strings.TrimSpace(rawBase)
	if trimmed == "" {
		return "", errors.New("autodl_comfyui base_url empty")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errors.New("autodl_comfyui base_url invalid")
	}
	return u.Scheme + "://" + u.Host, nil
}

// resolveAutoDLResolution maps standard studio aspect ratios / explicit strings
// to AutoDL.Art MiniMax H3 resolution labels ("768p竖" / "768p横").
func resolveAutoDLResolution(aspectRatio, resolution string) string {
	trimmedRes := strings.TrimSpace(resolution)
	if trimmedRes == "768p竖" || trimmedRes == "768p横" {
		return trimmedRes
	}
	switch strings.TrimSpace(aspectRatio) {
	case "16:9", "4:3", "21:9":
		return "768p横"
	default:
		return "768p竖"
	}
}

func collectAutoDLRefImages(req ImageGenRequest, opts VideoGenOptions) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, 9)
	add := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || seen[trimmed] || len(out) >= 9 {
			return
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	firstURL, lastURL := resolveVideoFrames(req, opts)
	if firstURL != "" {
		add(firstURL)
	}
	for _, ref := range req.ReferenceURLs {
		add(ref)
	}
	for _, b := range opts.ReferenceBindings {
		add(b.URL)
	}
	if lastURL != "" {
		add(lastURL)
	}
	return out
}

func extractAutoDLFirstResultURL(rawResults []json.RawMessage) string {
	for _, item := range rawResults {
		var strURL string
		if json.Unmarshal(item, &strURL) == nil && strings.TrimSpace(strURL) != "" {
			return strings.TrimSpace(strURL)
		}
		var obj struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(item, &obj) == nil && strings.TrimSpace(obj.URL) != "" {
			return strings.TrimSpace(obj.URL)
		}
	}
	return ""
}

func resolveAsyncVideoTimeout(timeoutMS int) time.Duration {
	if timeoutMS <= 0 {
		return 30 * time.Minute
	}
	d := time.Duration(timeoutMS) * time.Millisecond
	if d < 20*time.Minute {
		return 20 * time.Minute
	}
	if d > 60*time.Minute {
		return 60 * time.Minute
	}
	return d
}

func runAutoDLComfyUIWorkflow(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	workflowID string,
	payload map[string]any,
) (string, error) {
	origin, err := autoDLOrigin(provider.BaseURL)
	if err != nil {
		return "", err
	}
	wfID := strings.TrimSpace(workflowID)
	if wfID == "" {
		return "", errors.New("autodl_comfyui workflow model_code empty")
	}
	if client == nil {
		client = &http.Client{Timeout: 120 * time.Second}
	}

	submitURL := origin + autoDLWorkflowSubmitPrefix + url.PathEscape(wfID)
	var (
		status int
		body   []byte
	)
	backoffs := []time.Duration{1 * time.Second, 3 * time.Second}
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(backoffs[attempt-1])
			select {
			case <-ctx.Done():
				timer.Stop()
				return "", ctx.Err()
			case <-timer.C:
			}
		}
		status, body, err = doJSONProviderCall(ctx, client, http.MethodPost, submitURL, catalog.ProtocolAutoDLComfyUI, apiKey, payload)
		if err == nil && status >= 200 && status < 300 {
			break
		}
		if ctx.Err() != nil || !isTransientDashScopeError(err, status) {
			break
		}
	}
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("autodl comfyui submit HTTP %d: %s", status, sanitizeImageErrorSnippet(body))
	}
	var submitResp struct {
		Code string `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			TaskID string `json:"task_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &submitResp); err != nil {
		return "", fmt.Errorf("parse autodl comfyui submit response: %w", err)
	}
	if submitResp.Code != "" && !strings.EqualFold(submitResp.Code, "Success") {
		return "", fmt.Errorf("autodl comfyui submit error (%s): %s", submitResp.Code, sanitizeImageErrorSnippet([]byte(submitResp.Msg)))
	}
	taskID := strings.TrimSpace(submitResp.Data.TaskID)
	if taskID == "" {
		return "", errors.New("autodl comfyui response missing data.task_id")
	}

	pollURL := origin + autoDLWorkflowResultPrefix + url.PathEscape(taskID)
	pollCtx, cancel := context.WithTimeout(ctx, resolveAsyncVideoTimeout(provider.TimeoutMS))
	defer cancel()
	tick := time.NewTicker(resolveProviderPollInterval(provider))
	defer tick.Stop()

	consecutivePollErrs := 0
	for {
		ps, pBody, pErr := doJSONProviderCall(pollCtx, client, http.MethodGet, pollURL, catalog.ProtocolAutoDLComfyUI, apiKey, nil)
		if pErr != nil {
			if pollCtx.Err() == nil && isTransientDashScopeError(pErr, 0) && consecutivePollErrs < 8 {
				consecutivePollErrs++
				select {
				case <-pollCtx.Done():
					return "", pollCtx.Err()
				case <-tick.C:
					continue
				}
			}
			return "", pErr
		}
		if ps >= 400 && isTransientDashScopeError(nil, ps) && consecutivePollErrs < 8 {
			consecutivePollErrs++
			select {
			case <-pollCtx.Done():
				return "", pollCtx.Err()
			case <-tick.C:
				continue
			}
		}
		consecutivePollErrs = 0
		if ps >= 200 && ps < 300 {
			var pr struct {
				Code string `json:"code"`
				Msg  string `json:"msg"`
				Data struct {
					Status  string            `json:"status"`
					Message string            `json:"message"`
					Results []json.RawMessage `json:"results"`
				} `json:"data"`
			}
			if json.Unmarshal(pBody, &pr) == nil {
				if pr.Code != "" && !strings.EqualFold(pr.Code, "Success") {
					return "", fmt.Errorf("autodl comfyui poll error (%s): %s", pr.Code, sanitizeImageErrorSnippet([]byte(pr.Msg)))
				}
				switch strings.ToLower(strings.TrimSpace(pr.Data.Status)) {
				case "success", "succeeded", "completed":
					if resultURL := extractAutoDLFirstResultURL(pr.Data.Results); resultURL != "" {
						return resultURL, nil
					}
					return "", errors.New("autodl comfyui completed without result url")
				case "failed", "fail", "error", "cancelled":
					msg := pr.Data.Message
					if msg == "" {
						msg = pr.Msg
					}
					return "", fmt.Errorf("autodl comfyui workflow %s: %s", pr.Data.Status, sanitizeImageErrorSnippet([]byte(msg)))
				}
			}
		}
		select {
		case <-pollCtx.Done():
			return "", pollCtx.Err()
		case <-tick.C:
		}
	}
}

// GenerateAutoDLComfyUIVideo calls an AutoDL.Art managed ComfyUI video workflow
// such as minimax_h3_adl_int8 (supports up to 9 reference images and 3 reference audios).
func GenerateAutoDLComfyUIVideo(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	req ImageGenRequest,
	opts VideoGenOptions,
) (*MediaGenResult, error) {
	duration := opts.DurationSeconds
	if duration <= 0 {
		duration = 5
	} else if duration > 15 {
		duration = 15
	}
	payload := map[string]any{
		"prompt":     strings.TrimSpace(req.Prompt),
		"duration":   duration,
		"resolution": resolveAutoDLResolution(req.AspectRatio, opts.Resolution),
	}
	if req.Seed != nil {
		payload["seed"] = *req.Seed
	}
	refs := collectAutoDLRefImages(req, opts)
	for i, ref := range refs {
		payload[fmt.Sprintf("ref_image_%d", i)] = ref
	}
	if audioURL := strings.TrimSpace(opts.DrivingAudioURL); audioURL != "" {
		payload["ref_audio_0"] = audioURL
	}
	resultURL, err := runAutoDLComfyUIWorkflow(ctx, client, provider, apiKey, modelCode, payload)
	if err != nil {
		return nil, err
	}
	return &MediaGenResult{
		MediaURL: resultURL,
		Usage:    &UpstreamUsage{DurationSeconds: float64(duration)},
	}, nil
}

// GenerateAutoDLComfyUIImage calls an AutoDL.Art managed ComfyUI image workflow.
func GenerateAutoDLComfyUIImage(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	req ImageGenRequest,
) (*ImageGenResult, error) {
	payload := map[string]any{
		"prompt": strings.TrimSpace(req.Prompt),
	}
	if strings.TrimSpace(req.NegativePrompt) != "" {
		payload["negative_prompt"] = strings.TrimSpace(req.NegativePrompt)
	}
	if req.Seed != nil {
		payload["seed"] = *req.Seed
	}
	for i, ref := range req.ReferenceURLs {
		if i >= 9 {
			break
		}
		if trimmed := strings.TrimSpace(ref); trimmed != "" {
			payload[fmt.Sprintf("ref_image_%d", i)] = trimmed
		}
	}
	resultURL, err := runAutoDLComfyUIWorkflow(ctx, client, provider, apiKey, modelCode, payload)
	if err != nil {
		return nil, err
	}
	return &ImageGenResult{
		MediaURL: resultURL,
		Mode:     "live_autodl_comfyui_image",
	}, nil
}

func curatedAutoDLModels() []catalog.UpstreamModel {
	return []catalog.UpstreamModel{
		{
			ID:          "minimax_h3_adl_int8",
			DisplayName: "MiniMax H3 多图多音视频 (INT8)",
			OwnedBy:     "autodl.art",
		},
	}
}
