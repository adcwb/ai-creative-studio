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

type dashScopeResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Output  struct {
		TaskID   string `json:"task_id"`
		Status   string `json:"task_status"`
		Code     string `json:"code"`
		Message  string `json:"message"`
		VideoURL string `json:"video_url"`
		Audio    struct {
			URL string `json:"url"`
		} `json:"audio"`
		Results []struct {
			URL string `json:"url"`
		} `json:"results"`
	} `json:"output"`
}

func dashScopeRequest(ctx context.Context, client *http.Client, provider catalog.Provider, key, endpoint string, payload any, async bool) (*dashScopeResponse, error) {
	base, err := url.Parse(provider.BaseURL)
	if err != nil || base.Host == "" {
		return nil, errors.New("DashScope Base URL 无效")
	}
	base.Path, base.RawPath, base.RawQuery, base.Fragment = "/api/v1/"+endpoint, "", "", ""
	if err := netguard.ValidateOutboundEndpoint(base.String()); err != nil {
		return nil, err
	}
	method := http.MethodGet
	var reader io.Reader
	if payload != nil {
		method = http.MethodPost
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, base.String(), reader)
	if err != nil {
		return nil, err
	}
	applyProviderAuthHeaders(req, provider.Protocol, key)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if async {
		req.Header.Set("X-DashScope-Async", "enable")
	}
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var out dashScopeResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("DashScope HTTP %d: %w", res.StatusCode, err)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 || out.Code != "" {
		message := sanitizeImageErrorSnippet([]byte(out.Message))
		if out.Code == "Throttling.AllocationQuota" && strings.Contains(strings.ToLower(message), "token-plan") {
			message = "百炼 Token Plan 配额已用尽，请在额度恢复或管理员调整供应商配置后重新生成。 " + message
		}
		return nil, fmt.Errorf("DashScope HTTP %d (%s): %s", res.StatusCode, out.Code, message)
	}
	return &out, nil
}

func dashScopeJob(ctx context.Context, client *http.Client, provider catalog.Provider, key, endpoint string, payload any) (*dashScopeResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 16*time.Minute)
	defer cancel()
	out, err := dashScopeRequest(ctx, client, provider, key, endpoint, payload, true)
	if err != nil {
		return nil, err
	}
	id := out.Output.TaskID
	if id == "" || strings.ContainsAny(id, "/\\?#") {
		return nil, errors.New("DashScope 未返回有效任务编号")
	}
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		switch out.Output.Status {
		case "SUCCEEDED":
			return out, nil
		case "", "PENDING", "RUNNING":
		default:
			return nil, fmt.Errorf("DashScope 任务 %s (%s): %s", out.Output.Status, out.Output.Code, sanitizeImageErrorSnippet([]byte(out.Output.Message)))
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-tick.C:
		}
		out, err = dashScopeRequest(ctx, client, provider, key, "tasks/"+id, nil, false)
		if err != nil {
			return nil, err
		}
	}
}

func GenerateMaskedImage(ctx context.Context, client *http.Client, provider catalog.Provider, key, model string, req ImageGenRequest) (*ImageGenResult, error) {
	if model != "wanx2.1-imageedit" {
		return nil, fmt.Errorf("模型 %s 未接入蒙版编辑协议，请为 canvas.image_inpaint 绑定 wanx2.1-imageedit", model)
	}
	if len(req.ReferenceURLs) != 1 || !strings.HasPrefix(req.MaskData, "data:image/png;base64,") {
		return nil, errors.New("局部重绘需要一张原图和 PNG 蒙版")
	}
	out, err := dashScopeJob(ctx, client, provider, key, "services/aigc/image2image/image-synthesis", map[string]any{
		"model": model,
		"input": map[string]any{
			"function": "description_edit_with_mask", "prompt": req.Prompt,
			"base_image_url": req.ReferenceURLs[0], "mask_image_url": req.MaskData,
		},
		"parameters": map[string]any{"n": 1},
	})
	if err != nil {
		return nil, err
	}
	if len(out.Output.Results) == 0 || out.Output.Results[0].URL == "" {
		return nil, errors.New("蒙版编辑未返回图像")
	}
	return &ImageGenResult{MediaURL: out.Output.Results[0].URL, Mode: "dashscope_masked_edit"}, nil
}

func GenerateShotVideo(ctx context.Context, client *http.Client, provider catalog.Provider, key, model string, req ImageGenRequest, seconds int, firstFrame bool) (string, error) {
	if !catalog.SupportsDramaVideoModel(model) {
		return "", fmt.Errorf("模型 %s 未接入漫剧视频协议，请为 drama.shot_video 绑定 Wan 3.0 视频模型", model)
	}
	input := map[string]any{"prompt": req.Prompt}
	media := make([]map[string]string, 0, len(req.ReferenceURLs))
	for _, ref := range req.ReferenceURLs {
		kind := "reference_image"
		if firstFrame {
			kind = "first_frame"
		}
		media = append(media, map[string]string{"type": kind, "url": ref})
		if firstFrame {
			break
		}
	}
	if len(media) > 0 {
		input["media"] = media
	}
	params := map[string]any{}
	if seconds > 0 {
		params["duration"] = seconds
	}
	if req.AspectRatio != "" {
		params["ratio"] = req.AspectRatio
	}
	out, err := dashScopeJob(ctx, client, provider, key, "services/aigc/video-generation/video-synthesis", map[string]any{
		"model": model, "input": input, "parameters": params,
	})
	if err != nil {
		return "", err
	}
	if out.Output.VideoURL == "" {
		return "", errors.New("视频生成未返回产物")
	}
	return out.Output.VideoURL, nil
}

func GenerateShotVoice(ctx context.Context, client *http.Client, provider catalog.Provider, key, model, text, voice string) (string, error) {
	if !catalog.SupportsDramaVoiceModel(model) {
		return "", fmt.Errorf("模型 %s 未接入漫剧配音协议，请绑定支持 HTTP 合成的百炼 Qwen TTS 模型", model)
	}
	endpoint := "services/audio/tts/SpeechSynthesizer"
	voice = strings.TrimSpace(voice)
	input := map[string]any{"text": text, "format": "wav"}
	if strings.HasPrefix(model, "qwen3-tts-") {
		endpoint = "services/aigc/multimodal-generation/generation"
		delete(input, "format")
	}
	if voice == "" {
		switch {
		case strings.HasPrefix(model, "qwen-audio-3.0-tts-plus"):
			voice = "longanlingxin"
		case strings.HasPrefix(model, "qwen-audio-3.0-tts-flash"):
			voice = "longanfengyue"
		case strings.HasPrefix(model, "qwen-audio-3.1-tts-"):
			voice = "longanhuan_v3.1"
		case strings.HasPrefix(model, "qwen3-tts-flash"):
			voice = "Cherry"
		default:
			return "", fmt.Errorf("模型 %s 需要绑定该模型支持的音色 ID，请在角色设定中配置音色", model)
		}
	}
	input["voice"] = voice
	out, err := dashScopeRequest(ctx, client, provider, key, endpoint, map[string]any{"model": model, "input": input}, false)
	if err != nil {
		return "", err
	}
	if out.Output.Audio.URL == "" {
		if out.Output.Code != "" {
			return "", fmt.Errorf("百炼配音失败 (%s): %s", out.Output.Code, sanitizeImageErrorSnippet([]byte(out.Output.Message)))
		}
		return "", errors.New("配音未返回音频")
	}
	return out.Output.Audio.URL, nil
}
