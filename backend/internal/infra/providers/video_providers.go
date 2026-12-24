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

// VideoGenOptions carries extended video conditioning parameters across cloud and local video providers.
type VideoGenOptions struct {
	DurationSeconds   int
	FirstFrame        bool
	LastFrameURL      string
	ReferenceBindings []ReferenceBinding
	DrivingAudioURL   string
	GenerateAudio     bool
	Resolution        string
	ShotType          string // single | multi
	PromptExtend      *bool
	WorkflowJSON      map[string]any
}

// GenerateProviderVideo routes video generation requests across Kling, MiniMax, Volcengine Ark,
// ComfyUI HTTP workflows, and DashScope (Wan 2.x/3.0, HappyWan, HappyHorse) with first+last frame and multi-ref support.
func GenerateProviderVideo(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	req ImageGenRequest,
	opts VideoGenOptions,
) (*MediaGenResult, error) {
	if client == nil {
		client = &http.Client{Timeout: 120 * time.Second}
	}
	req = CompileVideoPromptDialect(provider.Protocol, modelCode, req, opts)
	switch provider.Protocol {
	case catalog.ProtocolKlingVideo:
		return generateKlingVideo(ctx, client, provider, apiKey, modelCode, req, opts)
	case catalog.ProtocolMinimaxVideo:
		return generateMinimaxVideo(ctx, client, provider, apiKey, modelCode, req, opts)
	case catalog.ProtocolArkVisual:
		return generateArkVideo(ctx, client, provider, apiKey, modelCode, req, opts)
	case catalog.ProtocolAutoDLComfyUI:
		return GenerateAutoDLComfyUIVideo(ctx, client, provider, apiKey, modelCode, req, opts)
	case catalog.ProtocolComfyUIHTTP:
		firstURL, lastURL := resolveVideoFrames(req, opts)
		res, err := ExecuteComfyUIMediaWorkflow(ctx, client, provider, apiKey, opts.WorkflowJSON, ComfyUIParams{
			Prompt:         req.Prompt,
			NegativePrompt: req.NegativePrompt,
			Seed:           req.Seed,
			ReferenceURLs:  req.ReferenceURLs,
			FirstFrameURL:  firstURL,
			LastFrameURL:   lastURL,
			AudioURL:       opts.DrivingAudioURL,
		}, true)
		if err != nil {
			return nil, err
		}
		return &MediaGenResult{MediaURL: res.MediaURL}, nil
	default:
		return GenerateShotVideoWithUsageAndTail(ctx, client, provider, apiKey, modelCode, req, opts)
	}
}

func resolveVideoFrames(req ImageGenRequest, opts VideoGenOptions) (firstURL, lastURL string) {
	if opts.FirstFrame && len(req.ReferenceURLs) > 0 {
		firstURL = strings.TrimSpace(req.ReferenceURLs[0])
		if strings.TrimSpace(opts.LastFrameURL) != "" {
			lastURL = strings.TrimSpace(opts.LastFrameURL)
		} else if len(req.ReferenceURLs) > 1 {
			lastURL = strings.TrimSpace(req.ReferenceURLs[1])
		}
		return firstURL, lastURL
	}
	if strings.TrimSpace(opts.LastFrameURL) != "" {
		lastURL = strings.TrimSpace(opts.LastFrameURL)
	}
	return "", lastURL
}

func doJSONProviderCall(ctx context.Context, client *http.Client, method, endpoint string, proto catalog.Protocol, apiKey string, payload any) (int, []byte, error) {
	if err := netguard.ValidateOutboundEndpoint(endpoint); err != nil {
		return 0, nil, err
	}
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	if payload != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	httpReq.Header.Set("Accept", "application/json")
	applyProviderAuthHeaders(httpReq, proto, apiKey)
	resp, err := client.Do(httpReq)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, body, err
}

func generateKlingVideo(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	req ImageGenRequest,
	opts VideoGenOptions,
) (*MediaGenResult, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	firstURL, lastURL := resolveVideoFrames(req, opts)
	subPath := "/videos/text2video"
	payload := map[string]any{
		"model_name": modelCode,
		"prompt":     req.Prompt,
	}
	if strings.TrimSpace(req.NegativePrompt) != "" {
		payload["negative_prompt"] = strings.TrimSpace(req.NegativePrompt)
	}
	if req.AspectRatio != "" {
		payload["aspect_ratio"] = req.AspectRatio
	}
	if opts.DurationSeconds > 0 {
		if opts.DurationSeconds >= 8 {
			payload["duration"] = "10"
		} else {
			payload["duration"] = "5"
		}
	}
	if firstURL != "" {
		subPath = "/videos/image2video"
		payload["image"] = firstURL
		if lastURL != "" {
			payload["image_tail"] = lastURL
		}
	} else if len(req.ReferenceURLs) > 1 {
		subPath = "/videos/multi-image2video"
		imageList := make([]map[string]string, 0, len(req.ReferenceURLs))
		for _, ref := range req.ReferenceURLs {
			if trimmed := strings.TrimSpace(ref); trimmed != "" {
				imageList = append(imageList, map[string]string{"image": trimmed})
			}
		}
		payload["image_list"] = imageList
	}
	submitURL := base + subPath
	status, body, err := doJSONProviderCall(ctx, client, http.MethodPost, submitURL, provider.Protocol, apiKey, payload)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("kling video submit HTTP %d: %s", status, sanitizeImageErrorSnippet(body))
	}
	var submitResp struct {
		Data struct {
			TaskID string `json:"task_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &submitResp); err != nil || strings.TrimSpace(submitResp.Data.TaskID) == "" {
		return nil, errors.New("kling video response missing task_id")
	}
	taskID := strings.TrimSpace(submitResp.Data.TaskID)
	pollURL := fmt.Sprintf("%s/%s", base+subPath, url.PathEscape(taskID))

	pollCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	tick := time.NewTicker(resolveProviderPollInterval(provider))
	defer tick.Stop()
	for {
		ps, pBody, pErr := doJSONProviderCall(pollCtx, client, http.MethodGet, pollURL, provider.Protocol, apiKey, nil)
		if pErr != nil {
			return nil, pErr
		}
		if ps >= 200 && ps < 300 {
			var pr struct {
				Data struct {
					TaskStatus    string `json:"task_status"`
					TaskStatusMsg string `json:"task_status_msg"`
					TaskResult    struct {
						Videos []struct {
							URL      string  `json:"url"`
							Duration float64 `json:"duration,string"`
						} `json:"videos"`
					} `json:"task_result"`
				} `json:"data"`
			}
			if json.Unmarshal(pBody, &pr) == nil {
				switch strings.ToLower(pr.Data.TaskStatus) {
				case "succeed", "succeeded", "completed":
					if len(pr.Data.TaskResult.Videos) > 0 && pr.Data.TaskResult.Videos[0].URL != "" {
						return &MediaGenResult{
							MediaURL: pr.Data.TaskResult.Videos[0].URL,
							Usage:    &UpstreamUsage{DurationSeconds: pr.Data.TaskResult.Videos[0].Duration},
						}, nil
					}
					return nil, errors.New("kling video completed without url")
				case "failed", "error":
					return nil, fmt.Errorf("kling video failed: %s", sanitizeImageErrorSnippet([]byte(pr.Data.TaskStatusMsg)))
				}
			}
		}
		select {
		case <-pollCtx.Done():
			return nil, pollCtx.Err()
		case <-tick.C:
		}
	}
}

func generateMinimaxVideo(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	req ImageGenRequest,
	opts VideoGenOptions,
) (*MediaGenResult, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	firstURL, lastURL := resolveVideoFrames(req, opts)
	payload := map[string]any{
		"model":  modelCode,
		"prompt": req.Prompt,
	}
	if opts.DurationSeconds > 0 {
		payload["duration"] = opts.DurationSeconds
	}
	if firstURL != "" {
		payload["first_frame_image"] = firstURL
	}
	if lastURL != "" {
		payload["last_frame_image"] = lastURL
	}
	submitURL := base + "/video_generation"
	status, body, err := doJSONProviderCall(ctx, client, http.MethodPost, submitURL, provider.Protocol, apiKey, payload)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("minimax video submit HTTP %d: %s", status, sanitizeImageErrorSnippet(body))
	}
	var submitResp struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(body, &submitResp); err != nil || strings.TrimSpace(submitResp.TaskID) == "" {
		return nil, errors.New("minimax video response missing task_id")
	}
	taskID := strings.TrimSpace(submitResp.TaskID)
	pollURL := fmt.Sprintf("%s/query/video_generation?task_id=%s", base, url.QueryEscape(taskID))

	pollCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	tick := time.NewTicker(resolveProviderPollInterval(provider))
	defer tick.Stop()
	for {
		ps, pBody, pErr := doJSONProviderCall(pollCtx, client, http.MethodGet, pollURL, provider.Protocol, apiKey, nil)
		if pErr != nil {
			return nil, pErr
		}
		if ps >= 200 && ps < 300 {
			var pr struct {
				Status      string `json:"status"`
				DownloadURL string `json:"download_url"`
				FileID      string `json:"file_id"`
				BaseResp    struct {
					StatusMsg string `json:"status_msg"`
				} `json:"base_resp"`
			}
			if json.Unmarshal(pBody, &pr) == nil {
				switch strings.ToLower(pr.Status) {
				case "success", "succeeded":
					if pr.DownloadURL != "" {
						return &MediaGenResult{MediaURL: pr.DownloadURL}, nil
					}
					if pr.FileID != "" {
						retURL := fmt.Sprintf("%s/files/retrieve?file_id=%s", base, url.QueryEscape(pr.FileID))
						rs, rBody, rErr := doJSONProviderCall(pollCtx, client, http.MethodGet, retURL, provider.Protocol, apiKey, nil)
						if rErr == nil && rs >= 200 && rs < 300 {
							var fr struct {
								File struct {
									DownloadURL string `json:"download_url"`
								} `json:"file"`
							}
							if json.Unmarshal(rBody, &fr) == nil && fr.File.DownloadURL != "" {
								return &MediaGenResult{MediaURL: fr.File.DownloadURL}, nil
							}
						}
					}
					return nil, errors.New("minimax video completed without download_url")
				case "fail", "failed":
					return nil, fmt.Errorf("minimax video failed: %s", sanitizeImageErrorSnippet([]byte(pr.BaseResp.StatusMsg)))
				}
			}
		}
		select {
		case <-pollCtx.Done():
			return nil, pollCtx.Err()
		case <-tick.C:
		}
	}
}

func generateArkVideo(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	req ImageGenRequest,
	opts VideoGenOptions,
) (*MediaGenResult, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	firstURL, lastURL := resolveVideoFrames(req, opts)
	promptText := req.Prompt
	if req.AspectRatio != "" {
		promptText += " --ratio " + req.AspectRatio
	}
	if opts.DurationSeconds > 0 {
		promptText += fmt.Sprintf(" --duration %d", opts.DurationSeconds)
	}
	if res := strings.TrimSpace(opts.Resolution); res != "" {
		promptText += " --resolution " + strings.ToLower(res)
	}
	if req.Seed != nil {
		promptText += fmt.Sprintf(" --seed %d", *req.Seed)
	}
	content := []map[string]any{
		{"type": "text", "text": promptText},
	}
	if firstURL != "" {
		content = append(content, map[string]any{
			"type":      "image_url",
			"image_url": map[string]string{"url": firstURL},
			"role":      "first_frame",
		})
	}
	if lastURL != "" {
		content = append(content, map[string]any{
			"type":      "image_url",
			"image_url": map[string]string{"url": lastURL},
			"role":      "last_frame",
		})
	}
	if !opts.FirstFrame {
		for _, ref := range req.ReferenceURLs {
			if trimmed := strings.TrimSpace(ref); trimmed != "" {
				content = append(content, map[string]any{
					"type":      "image_url",
					"image_url": map[string]string{"url": trimmed},
					"role":      "reference_image",
				})
			}
		}
	}
	submitURL := base + "/contents/generations/tasks"
	status, body, err := doJSONProviderCall(ctx, client, http.MethodPost, submitURL, provider.Protocol, apiKey, map[string]any{
		"model":   modelCode,
		"content": content,
	})
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("ark video submit HTTP %d: %s", status, sanitizeImageErrorSnippet(body))
	}
	var submitResp struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &submitResp); err != nil || strings.TrimSpace(submitResp.ID) == "" {
		return nil, errors.New("ark video response missing task id")
	}
	pollURL := fmt.Sprintf("%s/contents/generations/tasks/%s", base, url.PathEscape(strings.TrimSpace(submitResp.ID)))

	pollCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	tick := time.NewTicker(resolveProviderPollInterval(provider))
	defer tick.Stop()
	for {
		ps, pBody, pErr := doJSONProviderCall(pollCtx, client, http.MethodGet, pollURL, provider.Protocol, apiKey, nil)
		if pErr != nil {
			return nil, pErr
		}
		if ps >= 200 && ps < 300 {
			var pr struct {
				Status  string `json:"status"`
				Content struct {
					VideoURL string `json:"video_url"`
				} `json:"content"`
				Error struct {
					Message string `json:"message"`
				} `json:"error"`
				Usage json.RawMessage `json:"usage"`
			}
			if json.Unmarshal(pBody, &pr) == nil {
				switch strings.ToLower(pr.Status) {
				case "succeeded", "completed":
					if pr.Content.VideoURL != "" {
						return &MediaGenResult{
							MediaURL: pr.Content.VideoURL,
							Usage:    ParseUpstreamUsage(pr.Usage),
						}, nil
					}
					return nil, errors.New("ark video completed without video_url")
				case "failed", "cancelled", "expired":
					return nil, fmt.Errorf("ark video %s: %s", pr.Status, sanitizeImageErrorSnippet([]byte(pr.Error.Message)))
				}
			}
		}
		select {
		case <-pollCtx.Done():
			return nil, pollCtx.Err()
		case <-tick.C:
		}
	}
}
