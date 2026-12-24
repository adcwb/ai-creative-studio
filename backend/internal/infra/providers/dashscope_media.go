package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

type dashScopeResponse struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Usage   json.RawMessage `json:"usage"`
	Output  struct {
		TaskID   string `json:"task_id"`
		Status   string `json:"task_status"`
		Code     string `json:"code"`
		Message  string `json:"message"`
		VideoURL string `json:"video_url"`
		Audio    struct {
			URL  string `json:"url"`
			Data string `json:"data"`
		} `json:"audio"`
		Results []struct {
			URL string `json:"url"`
		} `json:"results"`
	} `json:"output"`
}

// MediaGenResult holds generated video or voice output alongside upstream usage metrics.
type MediaGenResult struct {
	MediaURL string
	Usage    *UpstreamUsage
}

type dashScopeHTTPError struct {
	status  int
	code    string
	message string
}

func (e *dashScopeHTTPError) Error() string {
	return fmt.Sprintf("DashScope HTTP %d (%s): %s", e.status, e.code, e.message)
}

func isTransientDashScopeError(err error, statusCode int) bool {
	if err == nil && statusCode == 0 {
		return false
	}
	var httpErr *dashScopeHTTPError
	if errors.As(err, &httpErr) && statusCode == 0 {
		statusCode = httpErr.status
	}
	switch statusCode {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "awaiting headers") ||
		strings.Contains(lower, "connection reset") ||
		strings.Contains(lower, "broken pipe") ||
		strings.Contains(lower, "tls handshake timeout")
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
	var bodyBytes []byte
	if payload != nil {
		method = http.MethodPost
		bodyBytes, err = json.Marshal(payload)
		if err != nil {
			return nil, err
		}
	}
	if client == nil {
		client = http.DefaultClient
	}
	backoffs := []time.Duration{1 * time.Second, 3 * time.Second}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(backoffs[attempt-1])
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
		out, statusCode, reqErr := dashScopeRequestOnce(ctx, client, provider, key, base.String(), method, bodyBytes, async)
		if reqErr == nil {
			return out, nil
		}
		lastErr = reqErr
		if ctx.Err() != nil || !isTransientDashScopeError(reqErr, statusCode) {
			return nil, reqErr
		}
	}
	return nil, lastErr
}

func dashScopeRequestOnce(ctx context.Context, client *http.Client, provider catalog.Provider, key, targetURL, method string, bodyBytes []byte, async bool) (*dashScopeResponse, int, error) {
	var reader io.Reader
	if bodyBytes != nil {
		reader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, reader)
	if err != nil {
		return nil, 0, err
	}
	applyProviderAuthHeaders(req, provider.Protocol, key)
	if bodyBytes != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if async {
		req.Header.Set("X-DashScope-Async", "enable")
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	var out dashScopeResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil {
		return nil, res.StatusCode, fmt.Errorf("DashScope HTTP %d: %w", res.StatusCode, err)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 || out.Code != "" {
		return nil, res.StatusCode, &dashScopeHTTPError{
			status:  res.StatusCode,
			code:    out.Code,
			message: sanitizeImageErrorSnippet([]byte(out.Message)),
		}
	}
	return &out, res.StatusCode, nil
}

func dashScopeJob(ctx context.Context, client *http.Client, provider catalog.Provider, key, endpoint string, payload any) (*dashScopeResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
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
	consecutivePollErrs := 0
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
		nextOut, pollErr := dashScopeRequest(ctx, client, provider, key, "tasks/"+id, nil, false)
		if pollErr != nil {
			if ctx.Err() == nil && isTransientDashScopeError(pollErr, 0) && consecutivePollErrs < 5 {
				consecutivePollErrs++
				continue
			}
			return nil, pollErr
		}
		consecutivePollErrs = 0
		out = nextOut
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
	return &ImageGenResult{
		MediaURL: out.Output.Results[0].URL,
		Mode:     "dashscope_masked_edit",
		Usage:    ParseUpstreamUsage(out.Usage),
	}, nil
}

func isSupportedVideoModel(model string) bool {
	return IsSupportedDashScopeVideoModel(model)
}

func GenerateShotVideo(ctx context.Context, client *http.Client, provider catalog.Provider, key, model string, req ImageGenRequest, seconds int, firstFrame bool) (string, error) {
	res, err := GenerateShotVideoWithUsage(ctx, client, provider, key, model, req, seconds, firstFrame)
	if err != nil {
		return "", err
	}
	return res.MediaURL, nil
}

func GenerateShotVideoWithUsage(ctx context.Context, client *http.Client, provider catalog.Provider, key, model string, req ImageGenRequest, seconds int, firstFrame bool) (*MediaGenResult, error) {
	return GenerateShotVideoWithUsageAndTail(ctx, client, provider, key, model, req, VideoGenOptions{
		DurationSeconds: seconds,
		FirstFrame:      firstFrame,
	})
}

func GenerateShotVideoWithUsageAndTail(ctx context.Context, client *http.Client, provider catalog.Provider, key, model string, req ImageGenRequest, opts VideoGenOptions) (*MediaGenResult, error) {
	if !isSupportedVideoModel(model) {
		return nil, fmt.Errorf("模型 %s 未接入漫剧视频协议，请为 drama.shot_video 绑定 Wan 2.2/2.5/2.6/2.7/3.0 / HappyWan / HappyHorse 视频模型", model)
	}
	input := map[string]any{"prompt": req.Prompt}
	if neg := strings.TrimSpace(req.NegativePrompt); neg != "" {
		input["negative_prompt"] = neg
	}
	if audioURL := strings.TrimSpace(opts.DrivingAudioURL); audioURL != "" {
		input["audio_url"] = audioURL
	}
	media := make([]map[string]string, 0, len(req.ReferenceURLs)+1)
	if opts.FirstFrame {
		firstURL, lastURL := resolveVideoFrames(req, opts)
		if firstURL != "" {
			media = append(media, map[string]string{"type": "first_frame", "url": firstURL})
		}
		if lastURL != "" {
			media = append(media, map[string]string{"type": "last_frame", "url": lastURL})
		}
	} else {
		for _, ref := range req.ReferenceURLs {
			if trimmed := strings.TrimSpace(ref); trimmed != "" {
				media = append(media, map[string]string{"type": "reference_image", "url": trimmed})
			}
		}
		if lastURL := strings.TrimSpace(opts.LastFrameURL); lastURL != "" {
			media = append(media, map[string]string{"type": "last_frame", "url": lastURL})
		}
	}
	if len(media) > 0 {
		input["media"] = media
	}
	params := map[string]any{
		"watermark": false,
	}
	if opts.DurationSeconds > 0 {
		params["duration"] = opts.DurationSeconds
	}
	if req.AspectRatio != "" {
		params["ratio"] = req.AspectRatio
	}
	if res := strings.TrimSpace(opts.Resolution); res != "" {
		params["resolution"] = strings.ToUpper(res)
	}
	if st := strings.TrimSpace(opts.ShotType); st == "single" || st == "multi" {
		params["shot_type"] = st
	}
	if req.Seed != nil {
		params["seed"] = *req.Seed
	}
	if opts.PromptExtend != nil {
		params["prompt_extend"] = *opts.PromptExtend
	}
	if opts.GenerateAudio && strings.TrimSpace(opts.DrivingAudioURL) == "" {
		params["audio"] = true
	}
	out, err := dashScopeJob(ctx, client, provider, key, "services/aigc/video-generation/video-synthesis", map[string]any{
		"model": model, "input": input, "parameters": params,
	})
	if err != nil {
		return nil, err
	}
	if out.Output.VideoURL == "" {
		return nil, errors.New("视频生成未返回产物")
	}
	return &MediaGenResult{
		MediaURL: out.Output.VideoURL,
		Usage:    ParseUpstreamUsage(out.Usage),
	}, nil
}

func isMaleDashScopeVoice(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch lower {
	case "voice_corp_narrator", "voice_drama_hero", "voice_drama_lead", "ethan", "ryan":
		return true
	}
	for _, prefix := range []string{"longanlufeng", "longanyang", "longcheng", "longshuo", "longshu", "xunanchuan"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func normalizeDashScopeVoice(raw string) string {
	trimmed := strings.TrimSpace(raw)
	switch trimmed {
	case "", "voice_brand_warm":
		return "Cherry"
	case "voice_corp_narrator":
		return "Ethan"
	case "voice_drama_hero", "voice_drama_lead":
		return "Ryan"
	default:
		if strings.HasPrefix(trimmed, "voice_") || strings.HasPrefix(trimmed, "voc_") {
			return ""
		}
		return trimmed
	}
}

func qwenAudioTTSVoices(voice string) []string {
	trimmed := strings.TrimSpace(voice)
	lower := strings.ToLower(trimmed)
	var base []string
	switch lower {
	case "voice_corp_narrator":
		base = []string{"longanlufeng", "longshuo", "longshu", "xunanchuan_v3.1", "longcheng", "longanyang"}
	case "voice_drama_hero", "voice_drama_lead":
		base = []string{"longanyang", "longcheng", "longanlufeng", "xunanchuan_v3.1", "longshuo"}
	case "", "voice_brand_warm":
		base = []string{"longanhuan_v3.6", "longanlingxin", "longanlingxin_v3.1", "longanhuan_v3.1", "longxiaochun"}
	case "ethan", "ryan":
		base = []string{trimmed, "longanlufeng", "longanyang", "longcheng"}
	default:
		base = []string{trimmed}
	}
	seen := make(map[string]struct{}, len(base))
	out := make([]string, 0, len(base))
	for _, v := range base {
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func isDashScopeAuthError(err error) bool {
	var httpErr *dashScopeHTTPError
	return errors.As(err, &httpErr) && (httpErr.status == http.StatusUnauthorized || httpErr.status == http.StatusForbidden)
}

func dashScopeCompatibleSpeech(ctx context.Context, client *http.Client, provider catalog.Provider, key, model, text, voice string) (string, error) {
	base, err := url.Parse(provider.BaseURL)
	if err != nil || base.Host == "" {
		return "", errors.New("DashScope Base URL 无效")
	}
	base.Path, base.RawPath, base.RawQuery, base.Fragment = "/compatible-mode/v1/audio/speech", "", "", ""
	if err := netguard.ValidateOutboundEndpoint(base.String()); err != nil {
		return "", err
	}
	bodyBytes, err := json.Marshal(map[string]any{
		"model":           model,
		"input":           text,
		"voice":           voice,
		"response_format": "mp3",
	})
	if err != nil {
		return "", err
	}
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String(), bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	applyProviderAuthHeaders(req, provider.Protocol, key)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	const maxAudioBytes = 32 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAudioBytes+1))
	if err != nil {
		return "", err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", &dashScopeHTTPError{status: res.StatusCode, message: sanitizeImageErrorSnippet(body)}
	}
	ct := strings.ToLower(strings.TrimSpace(res.Header.Get("Content-Type")))
	if len(body) == 0 || len(body) > maxAudioBytes || strings.HasPrefix(ct, "application/json") || body[0] == '{' {
		return "", fmt.Errorf("DashScope compatible speech 返回无效响应: %s", sanitizeImageErrorSnippet(body))
	}
	return "data:audio/mpeg;base64," + base64.StdEncoding.EncodeToString(body), nil
}

func GenerateShotVoice(ctx context.Context, client *http.Client, provider catalog.Provider, key, model, text, voice string) (string, error) {
	res, err := GenerateShotVoiceWithUsage(ctx, client, provider, key, model, text, voice)
	if err != nil {
		return "", err
	}
	return res.MediaURL, nil
}

func GenerateShotVoiceWithUsage(ctx context.Context, client *http.Client, provider catalog.Provider, key, model, text, voice string) (*MediaGenResult, error) {
	return GenerateShotVoiceWithOptions(ctx, client, provider, key, model, text, voice, 1.0)
}

func extractDashScopeAudioMedia(out *dashScopeResponse) string {
	if out == nil {
		return ""
	}
	if u := strings.TrimSpace(out.Output.Audio.URL); u != "" {
		return u
	}
	if d := strings.TrimSpace(out.Output.Audio.Data); d != "" {
		if strings.HasPrefix(d, "data:") {
			return d
		}
		return "data:audio/wav;base64," + d
	}
	return ""
}

func dedupeStrings(items ...string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func GenerateShotVoiceWithOptions(ctx context.Context, client *http.Client, provider catalog.Provider, key, model, text, voice string, speed float64) (*MediaGenResult, error) {
	resolvedVoice := normalizeDashScopeVoice(voice)
	if resolvedVoice == "" {
		return nil, fmt.Errorf("自定义音色 %q 需要绑定真实音色或参考音频", voice)
	}
	if speed <= 0 {
		speed = 1.0
	}
	lowerModel := strings.ToLower(strings.TrimSpace(model))
	endpoint := "services/audio/tts/SpeechSynthesizer"
	isQwenAudioTTS := strings.HasPrefix(lowerModel, "qwen-audio-") && strings.Contains(lowerModel, "-tts-")
	if isQwenAudioTTS {
		candidates := qwenAudioTTSVoices(voice)
		var synthErr, mmErr, compatErr error
		for _, candidate := range candidates {
			inputMap := map[string]any{
				"text":        text,
				"voice":       candidate,
				"format":      "mp3",
				"sample_rate": 22050,
			}
			if speed != 1.0 {
				inputMap["rate"] = speed
			}
			payload := map[string]any{
				"model": model,
				"input": inputMap,
			}
			out, err := dashScopeRequest(ctx, client, provider, key, endpoint, payload, false)
			if err == nil {
				if media := extractDashScopeAudioMedia(out); media != "" {
					return &MediaGenResult{MediaURL: media, Usage: ParseUpstreamUsage(out.Usage)}, nil
				}
			}
			if err != nil {
				synthErr = err
				if isDashScopeAuthError(err) || ctx.Err() != nil {
					return nil, err
				}
			}
		}
		mmVoices := dedupeStrings(candidates[0], resolvedVoice, "Cherry")
		if isMaleDashScopeVoice(voice) {
			mmVoices = dedupeStrings(candidates[0], resolvedVoice, "Ethan", "Ryan")
		}
		for _, candidate := range mmVoices {
			fallbackInput := map[string]any{"text": text, "voice": candidate, "language_type": "Auto"}
			fbOut, fbErr := dashScopeRequest(ctx, client, provider, key, "services/aigc/multimodal-generation/generation", map[string]any{"model": model, "input": fallbackInput}, false)
			if fbErr == nil {
				if media := extractDashScopeAudioMedia(fbOut); media != "" {
					return &MediaGenResult{MediaURL: media, Usage: ParseUpstreamUsage(fbOut.Usage)}, nil
				}
			}
			if fbErr != nil {
				mmErr = fbErr
				if isDashScopeAuthError(fbErr) || ctx.Err() != nil {
					return nil, fbErr
				}
			}
		}
		limit := len(candidates)
		if limit > 2 {
			limit = 2
		}
		for _, candidate := range candidates[:limit] {
			if dataURI, speechErr := dashScopeCompatibleSpeech(ctx, client, provider, key, model, text, candidate); speechErr == nil && dataURI != "" {
				return &MediaGenResult{MediaURL: dataURI}, nil
			} else if speechErr != nil {
				compatErr = speechErr
				if isDashScopeAuthError(speechErr) || ctx.Err() != nil {
					return nil, speechErr
				}
			}
		}
		if synthErr != nil {
			return nil, synthErr
		}
		if mmErr != nil {
			return nil, mmErr
		}
		if compatErr != nil {
			return nil, compatErr
		}
		return nil, errors.New("配音未返回音频")
	}
	switch {
	case strings.HasPrefix(lowerModel, "qwen3-tts-") || strings.HasPrefix(lowerModel, "qwen-tts"):
		mmVoices := dedupeStrings(resolvedVoice, "Cherry")
		if isMaleDashScopeVoice(voice) {
			mmVoices = dedupeStrings(resolvedVoice, "Ethan", "Ryan")
		}
		var lastErr error
		for _, candidate := range mmVoices {
			input := map[string]any{"text": text, "voice": candidate, "language_type": "Auto"}
			out, err := dashScopeRequest(ctx, client, provider, key, "services/aigc/multimodal-generation/generation", map[string]any{"model": model, "input": input}, false)
			if err == nil {
				if media := extractDashScopeAudioMedia(out); media != "" {
					return &MediaGenResult{MediaURL: media, Usage: ParseUpstreamUsage(out.Usage)}, nil
				}
			}
			if err != nil {
				lastErr = err
				if isDashScopeAuthError(err) || ctx.Err() != nil {
					return nil, err
				}
			}
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.New("配音未返回音频")
	case strings.HasPrefix(lowerModel, "cosyvoice"):
		candidates := qwenAudioTTSVoices(voice)
		var lastErr error
		for _, candidate := range candidates {
			params := map[string]any{"format": "mp3", "sample_rate": 24000}
			if speed != 1.0 {
				params["rate"] = speed
			}
			payload := map[string]any{
				"model":      model,
				"input":      map[string]any{"text": text, "voice": candidate},
				"parameters": params,
			}
			out, err := dashScopeRequest(ctx, client, provider, key, endpoint, payload, false)
			if err == nil {
				if media := extractDashScopeAudioMedia(out); media != "" {
					return &MediaGenResult{MediaURL: media, Usage: ParseUpstreamUsage(out.Usage)}, nil
				}
			}
			if err != nil {
				lastErr = err
				if isDashScopeAuthError(err) || ctx.Err() != nil {
					return nil, err
				}
			}
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.New("配音未返回音频")
	default:
		return nil, fmt.Errorf("模型 %s 未接入漫剧配音协议，请绑定 Qwen TTS 模型", model)
	}
}

// TranscribeDashScopeASR calls the native Bailian Token Plan / DashScope ASR endpoint:
// POST {origin}/api/v1/services/aigc/multimodal-generation/generation
func TranscribeDashScopeASR(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	key string,
	model string,
	audioBytes []byte,
	filename string,
	language string,
) ([]audio.TranscriptSegment, error) {
	if len(audioBytes) == 0 {
		return nil, errors.New("asr input audio is empty")
	}
	base, err := url.Parse(provider.BaseURL)
	if err != nil || base.Host == "" {
		return nil, errors.New("DashScope Base URL 无效")
	}
	base.Path, base.RawPath, base.RawQuery, base.Fragment = "/api/v1/services/aigc/multimodal-generation/generation", "", "", ""
	if err := netguard.ValidateOutboundEndpoint(base.String()); err != nil {
		return nil, err
	}

	audioFormat := strings.TrimPrefix(strings.ToLower(path.Ext(strings.TrimSpace(filename))), ".")
	if audioFormat == "" {
		audioFormat = "mp3"
	}
	mimeByFormat := map[string]string{
		"aac":  "audio/aac",
		"amr":  "audio/amr",
		"flac": "audio/flac",
		"m4a":  "audio/mp4",
		"mp3":  "audio/mpeg",
		"ogg":  "audio/ogg",
		"opus": "audio/opus",
		"wav":  "audio/wav",
		"webm": "audio/webm",
	}
	mimeType := mimeByFormat[audioFormat]
	if mimeType == "" {
		mimeType = http.DetectContentType(audioBytes)
	}
	dataURI := "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(audioBytes)

	params := map[string]any{
		"format": audioFormat,
	}
	if lang := strings.TrimSpace(language); lang != "" {
		short := strings.Split(lang, "-")[0]
		if short != "" {
			params["language_hints"] = []string{short}
		}
	}
	payload := map[string]any{
		"model": model,
		"input": map[string]any{
			"messages": []map[string]any{
				{
					"role": "user",
					"content": []map[string]any{
						{
							"type": "input_audio",
							"input_audio": map[string]any{
								"data": dataURI,
							},
						},
					},
				},
			},
		},
		"parameters": params,
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String(), bytes.NewReader(rawBody))
	if err != nil {
		return nil, err
	}
	applyProviderAuthHeaders(req, provider.Protocol, key)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var decoded struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Output  struct {
			Text     string `json:"text"`
			Sentence struct {
				Text  string `json:"text"`
				Words []struct {
					BeginTime int    `json:"begin_time"`
					EndTime   int    `json:"end_time"`
					Text      string `json:"text"`
				} `json:"words"`
			} `json:"sentence"`
			Choices []struct {
				Message struct {
					Content []struct {
						Text string `json:"text"`
					} `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		} `json:"output"`
		Usage struct {
			Duration float64 `json:"duration"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("DashScope ASR HTTP %d: %w", res.StatusCode, err)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 || decoded.Code != "" {
		return nil, &dashScopeHTTPError{
			status:  res.StatusCode,
			code:    decoded.Code,
			message: sanitizeImageErrorSnippet([]byte(decoded.Message)),
		}
	}
	if words := decoded.Output.Sentence.Words; len(words) > 0 {
		var segs []audio.TranscriptSegment
		var buf strings.Builder
		segStart := -1
		segEnd := 0
		flush := func() {
			text := strings.TrimSpace(buf.String())
			buf.Reset()
			if text == "" {
				segStart = -1
				return
			}
			if segStart < 0 {
				segStart = 0
			}
			if segEnd <= segStart {
				segEnd = segStart + 1000
			}
			segs = append(segs, audio.TranscriptSegment{
				ID:      fmt.Sprintf("seg_%d", len(segs)+1),
				Text:    text,
				StartMS: segStart,
				EndMS:   segEnd,
			})
			segStart = -1
		}
		for _, w := range words {
			wt := w.Text
			if strings.TrimSpace(wt) == "" {
				continue
			}
			if segStart < 0 {
				segStart = max(0, w.BeginTime)
			}
			if w.EndTime > segEnd {
				segEnd = w.EndTime
			}
			buf.WriteString(wt)
			if strings.ContainsAny(wt, "。！？!?") || (segEnd-segStart >= 12000 && strings.ContainsAny(wt, "，,；;")) {
				flush()
			}
		}
		flush()
		if len(segs) > 0 {
			return segs, nil
		}
	}
	text := strings.TrimSpace(decoded.Output.Sentence.Text)
	if text == "" {
		text = strings.TrimSpace(decoded.Output.Text)
	}
	if text == "" && len(decoded.Output.Choices) > 0 {
		var parts []string
		for _, c := range decoded.Output.Choices[0].Message.Content {
			if t := strings.TrimSpace(c.Text); t != "" {
				parts = append(parts, t)
			}
		}
		text = strings.Join(parts, "")
	}
	if text == "" {
		return nil, errors.New("语音识别未返回转写文本")
	}
	endMS := int(decoded.Usage.Duration * 1000)
	if endMS < 1000 {
		endMS = 3000
	}
	return []audio.TranscriptSegment{
		{
			ID:      "seg_1",
			Text:    text,
			StartMS: 0,
			EndMS:   endMS,
		},
	}, nil
}
