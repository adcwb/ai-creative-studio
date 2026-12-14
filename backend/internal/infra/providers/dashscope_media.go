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
		return nil, fmt.Errorf("DashScope HTTP %d (%s): %s", res.StatusCode, out.Code, sanitizeImageErrorSnippet([]byte(out.Message)))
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

func isMaskedEditCompatibleModel(model string) bool {
	lower := strings.ToLower(strings.TrimSpace(model))
	return lower == "wanx2.1-imageedit" || strings.HasPrefix(lower, "qwen-image") || strings.HasPrefix(lower, "wan2.7-image")
}

func GenerateMaskedImage(ctx context.Context, client *http.Client, provider catalog.Provider, key, model string, req ImageGenRequest) (*ImageGenResult, error) {
	if !isMaskedEditCompatibleModel(model) {
		return nil, fmt.Errorf("模型 %s 未接入蒙版编辑协议，请为 canvas.image_inpaint 绑定 wanx2.1-imageedit、qwen-image 或 wan2.7-image 模型", model)
	}
	if len(req.ReferenceURLs) != 1 || !strings.HasPrefix(req.MaskData, "data:image/png;base64,") {
		return nil, errors.New("局部重绘需要一张原图和 PNG 蒙版")
	}
	if strings.ToLower(strings.TrimSpace(model)) != "wanx2.1-imageedit" {
		editReq := req
		editReq.ReferenceURLs = []string{req.ReferenceURLs[0], req.MaskData}
		editReq.MaskData = ""
		editReq.Prompt = "请基于第一张原图，仅对第二张蒙版图中白色区域进行局部重绘，保持其余区域完全不变：" + strings.TrimSpace(req.Prompt)
		res, err := GenerateImage(ctx, client, provider, key, model, editReq)
		if err != nil {
			return nil, err
		}
		res.Mode = "dashscope_multimodal_inpaint"
		return res, nil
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

func isSupportedVideoModel(model string) bool {
	lower := strings.ToLower(strings.TrimSpace(model))
	return strings.HasPrefix(lower, "wan3.0-video") ||
		strings.HasPrefix(lower, "happywan") ||
		strings.HasPrefix(lower, "happyhorse")
}

func GenerateShotVideo(ctx context.Context, client *http.Client, provider catalog.Provider, key, model string, req ImageGenRequest, seconds int, firstFrame bool) (string, error) {
	if !isSupportedVideoModel(model) {
		return "", fmt.Errorf("模型 %s 未接入漫剧视频协议，请为 drama.shot_video 绑定 Wan 3.0 / HappyWan / HappyHorse 视频模型", model)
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

func normalizeDashScopeVoice(raw string) string {
	trimmed := strings.TrimSpace(raw)
	switch trimmed {
	case "", "voice_brand_warm":
		return "Cherry"
	case "voice_corp_narrator", "voice_drama_hero", "voice_drama_lead":
		return "Ethan"
	default:
		if strings.HasPrefix(trimmed, "voice_") || strings.HasPrefix(trimmed, "voc_") {
			return "Cherry"
		}
		return trimmed
	}
}

func cosyVoiceFallback(voice string) string {
	switch strings.ToLower(strings.TrimSpace(voice)) {
	case "ethan", "ryan", "voice_corp_narrator", "voice_drama_hero", "voice_drama_lead":
		return "longcheng"
	default:
		return "longxiaochun"
	}
}

func GenerateShotVoice(ctx context.Context, client *http.Client, provider catalog.Provider, key, model, text, voice string) (string, error) {
	resolvedVoice := normalizeDashScopeVoice(voice)
	endpoint := "services/audio/tts/SpeechSynthesizer"
	input := map[string]any{"text": text, "voice": resolvedVoice, "format": "mp3"}
	isQwenAudioTTS := strings.HasPrefix(model, "qwen-audio-") && strings.Contains(model, "-tts-")
	switch {
	case isQwenAudioTTS:
	case strings.HasPrefix(model, "qwen3-tts-"):
		endpoint = "services/aigc/multimodal-generation/generation"
		delete(input, "format")
	default:
		return "", fmt.Errorf("模型 %s 未接入漫剧配音协议，请绑定 Qwen TTS 模型", model)
	}
	out, err := dashScopeRequest(ctx, client, provider, key, endpoint, map[string]any{"model": model, "input": input}, false)
	if err != nil && isQwenAudioTTS {
		fallbackInput := map[string]any{"text": text, "voice": resolvedVoice, "language_type": "Auto"}
		if fbOut, fbErr := dashScopeRequest(ctx, client, provider, key, "services/aigc/multimodal-generation/generation", map[string]any{"model": model, "input": fallbackInput}, false); fbErr == nil && fbOut.Output.Audio.URL != "" {
			return fbOut.Output.Audio.URL, nil
		}
		cosyInput := map[string]any{"text": text, "voice": cosyVoiceFallback(resolvedVoice), "format": "mp3"}
		if cosyOut, cosyErr := dashScopeRequest(ctx, client, provider, key, "services/audio/tts/SpeechSynthesizer", map[string]any{"model": model, "input": cosyInput}, false); cosyErr == nil && cosyOut.Output.Audio.URL != "" {
			return cosyOut.Output.Audio.URL, nil
		}
	}
	if err != nil {
		return "", err
	}
	if out.Output.Audio.URL == "" {
		return "", errors.New("配音未返回音频")
	}
	return out.Output.Audio.URL, nil
}
