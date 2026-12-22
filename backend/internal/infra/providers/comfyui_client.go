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
	Extra          map[string]any
}

// ExecuteComfyUIWorkflow submits a ComfyUI API workflow graph to {base}/prompt,
// polls {base}/history/{prompt_id}, downloads the first generated image from {base}/view,
// and returns it as a base64 data URI inside ImageGenResult.
func ExecuteComfyUIWorkflow(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	workflowJSON map[string]any,
	params ComfyUIParams,
) (*ImageGenResult, error) {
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
		filename, subfolder, imgType, statusErr, done, err := pollComfyUIHistory(pollCtx, client, provider.Protocol, apiKey, historyURL, promptID)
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
			return &ImageGenResult{
				MediaURL: "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(imgBytes),
				Mode:     "live_comfyui_workflow",
			}, nil
		}
		select {
		case <-pollCtx.Done():
			return nil, pollCtx.Err()
		case <-ticker.C:
		}
	}
}

func pollComfyUIHistory(ctx context.Context, client *http.Client, proto catalog.Protocol, apiKey, historyURL, promptID string) (filename, subfolder, imgType, execErr string, done bool, err error) {
	if err = netguard.ValidateOutboundEndpoint(historyURL); err != nil {
		return "", "", "", "", false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, historyURL, nil)
	if err != nil {
		return "", "", "", "", false, err
	}
	applyProviderAuthHeaders(req, proto, apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", "", "", false, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	_ = resp.Body.Close()
	if err != nil {
		return "", "", "", "", false, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", "", "", false, nil
	}
	var root map[string]struct {
		Status struct {
			StatusStr string `json:"status_str"`
			Completed bool   `json:"completed"`
		} `json:"status"`
		Outputs map[string]struct {
			Images []struct {
				Filename  string `json:"filename"`
				Subfolder string `json:"subfolder"`
				Type      string `json:"type"`
			} `json:"images"`
		} `json:"outputs"`
	}
	if json.Unmarshal(body, &root) != nil {
		return "", "", "", "", false, nil
	}
	entry, ok := root[promptID]
	if !ok {
		return "", "", "", "", false, nil
	}
	if strings.EqualFold(entry.Status.StatusStr, "error") {
		return "", "", "", "workflow failed on comfyui node", true, nil
	}
	for _, out := range entry.Outputs {
		if len(out.Images) > 0 && strings.TrimSpace(out.Images[0].Filename) != "" {
			img := out.Images[0]
			return img.Filename, img.Subfolder, img.Type, "", true, nil
		}
	}
	if entry.Status.Completed {
		return "", "", "", "workflow completed without image outputs", true, nil
	}
	return "", "", "", "", false, nil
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
			if !positiveInjected && strings.TrimSpace(params.Prompt) != "" {
				inputs["text"] = strings.TrimSpace(params.Prompt)
				positiveInjected = true
			} else if strings.TrimSpace(params.NegativePrompt) != "" {
				inputs["text"] = strings.TrimSpace(params.NegativePrompt)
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
