package providers

import (
	"bytes"
	"context"
	"encoding/base64"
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

// ComfyUIParams carries runtime overrides injected into a ComfyUI API workflow JSON graph.
type ComfyUIParams struct {
	Prompt         string
	NegativePrompt string
	Seed           *int64
	ReferenceURLs  []string
	FirstFrameURL  string
	LastFrameURL   string
	AudioURL       string
	Extra          map[string]any
}

// ComfyUIMediaResult carries either an image or video output retrieved from ComfyUI /history & /view.
type ComfyUIMediaResult struct {
	MediaURL  string
	MediaKind string // image | video
	Mode      string
}

// ExecuteComfyUIWorkflow submits a ComfyUI API workflow graph to {base}/prompt,
// polls {base}/history/{prompt_id}, downloads the generated image from {base}/view,
// and returns it as a base64 data URI inside ImageGenResult.
func ExecuteComfyUIWorkflow(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	workflowJSON map[string]any,
	params ComfyUIParams,
) (*ImageGenResult, error) {
	res, err := ExecuteComfyUIMediaWorkflow(ctx, client, provider, apiKey, workflowJSON, params, false)
	if err != nil {
		return nil, err
	}
	return &ImageGenResult{
		MediaURL: res.MediaURL,
		Mode:     res.Mode,
	}, nil
}

// ExecuteComfyUIMediaWorkflow executes a ComfyUI API workflow graph supporting both image and video outputs
// (videos / gifs / images) plus universal placeholder injection ($PROMPT, $FIRST_FRAME, $LAST_FRAME, $REF_N, $AUDIO_URL).
func ExecuteComfyUIMediaWorkflow(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	workflowJSON map[string]any,
	params ComfyUIParams,
	expectVideo bool,
) (*ComfyUIMediaResult, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	if base == "" {
		return nil, errors.New("comfyui base_url empty")
	}
	if len(workflowJSON) == 0 {
		return nil, errors.New("comfyui workflow_json is empty")
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}

	graph := applyComfyUIParams(workflowJSON, params)
	promptEndpoint := base + "/prompt"
	if err := netguard.ValidateOutboundEndpoint(promptEndpoint); err != nil {
		return nil, err
	}
	reqBytes, err := json.Marshal(map[string]any{
		"prompt":    graph,
		"client_id": "studio-v2-worker",
	})
	if err != nil {
		return nil, fmt.Errorf("marshal comfyui prompt: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, promptEndpoint, bytes.NewReader(reqBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	applyProviderAuthHeaders(httpReq, provider.Protocol, apiKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("comfyui submit failed: %w", err)
	}
	submitBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("comfyui submit status %d: %s", resp.StatusCode, sanitizeImageErrorSnippet(submitBody))
	}
	var submitResp struct {
		PromptID string `json:"prompt_id"`
	}
	if err := json.Unmarshal(submitBody, &submitResp); err != nil || strings.TrimSpace(submitResp.PromptID) == "" {
		return nil, errors.New("comfyui response missing prompt_id")
	}
	promptID := strings.TrimSpace(submitResp.PromptID)

	timeout := 10 * time.Minute
	if provider.TimeoutMS > 0 && time.Duration(provider.TimeoutMS)*time.Millisecond < timeout {
		timeout = time.Duration(provider.TimeoutMS) * time.Millisecond
		if timeout < 5*time.Second {
			timeout = 5 * time.Second
		}
	}
	pollCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	interval := resolveProviderPollInterval(provider)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	historyURL := base + "/history/" + url.PathEscape(promptID)
	for {
		filename, subfolder, imgType, mediaKind, statusErr, done, err := pollComfyUIHistoryMedia(pollCtx, client, provider.Protocol, apiKey, historyURL, promptID, expectVideo)
		if err != nil {
			return nil, err
		}
		if statusErr != "" {
			return nil, fmt.Errorf("comfyui execution error: %s", statusErr)
		}
		if done && filename != "" {
			q := url.Values{}
			q.Set("filename", filename)
			if subfolder != "" {
				q.Set("subfolder", subfolder)
			}
			if imgType != "" {
				q.Set("type", imgType)
			}
			viewURL := base + "/view?" + q.Encode()
			if err := netguard.ValidateOutboundEndpoint(viewURL); err != nil {
				return nil, err
			}
			if mediaKind == "video" {
				return &ComfyUIMediaResult{
					MediaURL:  viewURL,
					MediaKind: "video",
					Mode:      "live_comfyui_video_workflow",
				}, nil
			}
			vReq, err := http.NewRequestWithContext(pollCtx, http.MethodGet, viewURL, nil)
			if err != nil {
				return nil, err
			}
			applyProviderAuthHeaders(vReq, provider.Protocol, apiKey)
			vResp, err := client.Do(vReq)
			if err != nil {
				return nil, fmt.Errorf("comfyui view failed: %w", err)
			}
			imgBytes, rdErr := io.ReadAll(io.LimitReader(vResp.Body, maxImageResponseBytes))
			_ = vResp.Body.Close()
			if rdErr != nil {
				return nil, rdErr
			}
			if vResp.StatusCode < 200 || vResp.StatusCode >= 300 || len(imgBytes) == 0 {
				return nil, fmt.Errorf("comfyui view status %d", vResp.StatusCode)
			}
			ct := strings.TrimSpace(strings.Split(vResp.Header.Get("Content-Type"), ";")[0])
			if ct == "" || ct == "application/octet-stream" {
				ct = http.DetectContentType(imgBytes)
			}
			return &ComfyUIMediaResult{
				MediaURL:  "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(imgBytes),
				MediaKind: "image",
				Mode:      "live_comfyui_workflow",
			}, nil
		}
		select {
		case <-pollCtx.Done():
			return nil, pollCtx.Err()
		case <-ticker.C:
		}
	}
}

type comfyOutputFile struct {
	Filename  string `json:"filename"`
	Subfolder string `json:"subfolder"`
	Type      string `json:"type"`
}

func pollComfyUIHistoryMedia(ctx context.Context, client *http.Client, proto catalog.Protocol, apiKey, historyURL, promptID string, expectVideo bool) (filename, subfolder, imgType, mediaKind, execErr string, done bool, err error) {
	if err = netguard.ValidateOutboundEndpoint(historyURL); err != nil {
		return "", "", "", "", "", false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, historyURL, nil)
	if err != nil {
		return "", "", "", "", "", false, err
	}
	applyProviderAuthHeaders(req, proto, apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", "", "", "", false, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	_ = resp.Body.Close()
	if err != nil {
		return "", "", "", "", "", false, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", "", "", "", false, nil
	}
	var root map[string]struct {
		Status struct {
			StatusStr string `json:"status_str"`
			Completed bool   `json:"completed"`
		} `json:"status"`
		Outputs map[string]struct {
			Videos []comfyOutputFile `json:"videos"`
			Gifs   []comfyOutputFile `json:"gifs"`
			Images []comfyOutputFile `json:"images"`
		} `json:"outputs"`
	}
	if json.Unmarshal(body, &root) != nil {
		return "", "", "", "", "", false, nil
	}
	entry, ok := root[promptID]
	if !ok {
		return "", "", "", "", "", false, nil
	}
	if strings.EqualFold(entry.Status.StatusStr, "error") {
		return "", "", "", "", "workflow failed on comfyui node", true, nil
	}
	if expectVideo {
		for _, out := range entry.Outputs {
			for _, list := range [][]comfyOutputFile{out.Videos, out.Gifs} {
				if len(list) > 0 && strings.TrimSpace(list[0].Filename) != "" {
					f := list[0]
					return f.Filename, f.Subfolder, f.Type, "video", "", true, nil
				}
			}
		}
	}
	for _, out := range entry.Outputs {
		if len(out.Videos) > 0 && strings.TrimSpace(out.Videos[0].Filename) != "" {
			f := out.Videos[0]
			return f.Filename, f.Subfolder, f.Type, "video", "", true, nil
		}
		if len(out.Gifs) > 0 && strings.TrimSpace(out.Gifs[0].Filename) != "" {
			f := out.Gifs[0]
			return f.Filename, f.Subfolder, f.Type, "video", "", true, nil
		}
		if len(out.Images) > 0 && strings.TrimSpace(out.Images[0].Filename) != "" {
			img := out.Images[0]
			kind := "image"
			if isVideoFilename(img.Filename) {
				kind = "video"
			}
			return img.Filename, img.Subfolder, img.Type, kind, "", true, nil
		}
	}
	if entry.Status.Completed {
		return "", "", "", "", "workflow completed without media outputs", true, nil
	}
	return "", "", "", "", "", false, nil
}

func isVideoFilename(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, ext := range []string{".mp4", ".webm", ".mov", ".mkv", ".avi", ".gif"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func substituteComfyPlaceholder(val string, params ComfyUIParams) any {
	switch strings.TrimSpace(val) {
	case "$PROMPT":
		return strings.TrimSpace(params.Prompt)
	case "$NEGATIVE_PROMPT":
		return strings.TrimSpace(params.NegativePrompt)
	case "$SEED":
		if params.Seed != nil {
			return *params.Seed
		}
		return val
	case "$FIRST_FRAME":
		if strings.TrimSpace(params.FirstFrameURL) != "" {
			return strings.TrimSpace(params.FirstFrameURL)
		}
		if len(params.ReferenceURLs) > 0 {
			return strings.TrimSpace(params.ReferenceURLs[0])
		}
		return ""
	case "$LAST_FRAME":
		return strings.TrimSpace(params.LastFrameURL)
	case "$AUDIO_URL":
		return strings.TrimSpace(params.AudioURL)
	case "$REF_1":
		if len(params.ReferenceURLs) > 0 {
			return strings.TrimSpace(params.ReferenceURLs[0])
		}
		return ""
	case "$REF_2":
		if len(params.ReferenceURLs) > 1 {
			return strings.TrimSpace(params.ReferenceURLs[1])
		}
		return ""
	case "$REF_3":
		if len(params.ReferenceURLs) > 2 {
			return strings.TrimSpace(params.ReferenceURLs[2])
		}
		return ""
	case "$REF_4":
		if len(params.ReferenceURLs) > 3 {
			return strings.TrimSpace(params.ReferenceURLs[3])
		}
		return ""
	default:
		return val
	}
}

func applyComfyUIParams(src map[string]any, params ComfyUIParams) map[string]any {
	raw, err := json.Marshal(src)
	if err != nil {
		return src
	}
	var cloned map[string]any
	if err := json.Unmarshal(raw, &cloned); err != nil {
		return src
	}
	positiveInjected := false
	hasPlaceholderPrompt := false
	for _, v := range cloned {
		node, ok := v.(map[string]any)
		if !ok {
			continue
		}
		inputs, ok := node["inputs"].(map[string]any)
		if !ok {
			continue
		}
		for k, fv := range inputs {
			if s, ok := fv.(string); ok && strings.HasPrefix(strings.TrimSpace(s), "$") {
				if strings.TrimSpace(s) == "$PROMPT" {
					hasPlaceholderPrompt = true
				}
				inputs[k] = substituteComfyPlaceholder(s, params)
			}
		}
	}
	for _, v := range cloned {
		node, ok := v.(map[string]any)
		if !ok {
			continue
		}
		classType, _ := node["class_type"].(string)
		inputs, ok := node["inputs"].(map[string]any)
		if !ok {
			continue
		}
		switch classType {
		case "CLIPTextEncode":
			if !hasPlaceholderPrompt {
				if !positiveInjected && strings.TrimSpace(params.Prompt) != "" {
					inputs["text"] = strings.TrimSpace(params.Prompt)
					positiveInjected = true
				} else if strings.TrimSpace(params.NegativePrompt) != "" {
					inputs["text"] = strings.TrimSpace(params.NegativePrompt)
				}
			}
		case "KSampler", "KSamplerAdvanced":
			if params.Seed != nil {
				inputs["seed"] = *params.Seed
			}
		}
		if params.Extra != nil {
			if overrides, ok := params.Extra["node_overrides"].(map[string]any); ok {
				for key, val := range overrides {
					if _, exists := inputs[key]; exists {
						inputs[key] = val
					}
				}
			}
		}
	}
	return cloned
}
