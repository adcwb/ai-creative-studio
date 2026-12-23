package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

func decodeImageInputBytes(ctx context.Context, client *http.Client, raw string) ([]byte, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, "", errors.New("empty image input")
	}
	if strings.HasPrefix(trimmed, "data:") {
		meta, b64, ok := strings.Cut(trimmed, ",")
		if !ok {
			return nil, "", errors.New("invalid image data URI")
		}
		ct := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(meta, "data:"), ";base64"))
		data, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil, "", err
		}
		if ct == "" {
			ct = http.DetectContentType(data)
		}
		return data, ct, nil
	}
	if err := netguard.ValidateOutboundEndpoint(trimmed); err != nil {
		return nil, "", err
	}
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, trimmed, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("download reference image status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageResponseBytes))
	if err != nil {
		return nil, "", err
	}
	ct := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	if ct == "" || ct == "application/octet-stream" {
		ct = http.DetectContentType(data)
	}
	return data, ct, nil
}

func extForImageMIME(ct string) string {
	switch strings.ToLower(strings.TrimSpace(ct)) {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	default:
		return ".png"
	}
}

// GenerateOpenAIImageEdit calls POST {base}/images/edits (multipart/form-data) for reference/mask editing.
func GenerateOpenAIImageEdit(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	req ImageGenRequest,
	w, h int,
) (*ImageGenResult, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	endpoint := base + "/images/edits"
	if err := netguard.ValidateOutboundEndpoint(endpoint); err != nil {
		return nil, err
	}
	if len(req.ReferenceURLs) == 0 {
		return nil, errors.New("openai image edit requires at least one reference image")
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("model", modelCode)
	_ = mw.WriteField("prompt", req.Prompt)
	_ = mw.WriteField("n", "1")
	_ = mw.WriteField("size", fmt.Sprintf("%dx%d", w, h))

	writeImagePart := func(fieldName, raw string, idx int) error {
		imgBytes, ct, err := decodeImageInputBytes(ctx, client, raw)
		if err != nil {
			return err
		}
		hdr := make(textproto.MIMEHeader)
		hdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s_%d%s"`, fieldName, fieldName, idx, extForImageMIME(ct)))
		hdr.Set("Content-Type", ct)
		part, err := mw.CreatePart(hdr)
		if err != nil {
			return err
		}
		_, err = part.Write(imgBytes)
		return err
	}

	if len(req.ReferenceURLs) == 1 {
		if err := writeImagePart("image", req.ReferenceURLs[0], 0); err != nil {
			return nil, err
		}
	} else {
		for i, ref := range req.ReferenceURLs {
			if err := writeImagePart("image[]", ref, i); err != nil {
				return nil, err
			}
		}
	}
	if strings.TrimSpace(req.MaskData) != "" {
		if err := writeImagePart("mask", req.MaskData, 0); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	httpReq.Header.Set("Accept", "application/json")
	applyProviderAuthHeaders(httpReq, provider.Protocol, apiKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai image edit request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxImageResponseBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream openai image edit status %d: %s", resp.StatusCode, sanitizeImageErrorSnippet(body))
	}
	res, err := parseOpenAIImageResponse(body)
	if err != nil {
		return nil, err
	}
	res.Mode = "live_openai_image_edit"
	return res, nil
}

// GenerateArkImage calls Volcengine Ark /images/generations supporting text-to-image and image/image_urls reference conditioning.
func GenerateArkImage(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	req ImageGenRequest,
	w, h int,
) (*ImageGenResult, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	endpoint := base + "/images/generations"
	if err := netguard.ValidateOutboundEndpoint(endpoint); err != nil {
		return nil, err
	}
	payload := map[string]any{
		"model":  modelCode,
		"prompt": req.Prompt,
		"size":   fmt.Sprintf("%dx%d", w, h),
		"n":      1,
	}
	if strings.TrimSpace(req.NegativePrompt) != "" {
		payload["negative_prompt"] = strings.TrimSpace(req.NegativePrompt)
	}
	if req.Seed != nil {
		payload["seed"] = *req.Seed
	}
	if len(req.ReferenceURLs) == 1 {
		payload["image"] = strings.TrimSpace(req.ReferenceURLs[0])
	} else if len(req.ReferenceURLs) > 1 {
		payload["image"] = req.ReferenceURLs
	}
	status, body, err := postImageJSON(ctx, client, endpoint, provider.Protocol, apiKey, payload)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("upstream ark image status %d: %s", status, sanitizeImageErrorSnippet(body))
	}
	res, err := parseOpenAIImageResponse(body)
	if err != nil {
		return nil, err
	}
	res.Mode = "live_ark_image"
	return res, nil
}

// GenerateGeminiImage calls Gemini native generateContent with responseModalities: ["IMAGE", "TEXT"].
func GenerateGeminiImage(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	req ImageGenRequest,
) (*ImageGenResult, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	cleanModel := strings.TrimPrefix(strings.TrimSpace(modelCode), "models/")
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", base, cleanModel)
	if err := netguard.ValidateOutboundEndpoint(endpoint); err != nil {
		return nil, err
	}

	parts := make([]map[string]any, 0, 1+len(req.ReferenceURLs))
	for _, ref := range req.ReferenceURLs {
		imgBytes, ct, err := decodeImageInputBytes(ctx, client, ref)
		if err != nil {
			return nil, err
		}
		parts = append(parts, map[string]any{
			"inlineData": map[string]any{
				"mimeType": ct,
				"data":     base64.StdEncoding.EncodeToString(imgBytes),
			},
		})
	}
	if strings.TrimSpace(req.MaskData) != "" {
		maskBytes, maskCT, err := decodeImageInputBytes(ctx, client, req.MaskData)
		if err != nil {
			return nil, err
		}
		parts = append(parts, map[string]any{
			"inlineData": map[string]any{
				"mimeType": maskCT,
				"data":     base64.StdEncoding.EncodeToString(maskBytes),
			},
		})
	}
	promptText := strings.TrimSpace(req.Prompt)
	if strings.TrimSpace(req.AspectRatio) != "" {
		promptText += fmt.Sprintf(" (aspect ratio %s)", strings.TrimSpace(req.AspectRatio))
	}
	parts = append(parts, map[string]any{"text": promptText})

	genConfig := map[string]any{
		"responseModalities": []string{"IMAGE", "TEXT"},
	}
	imgConfig := map[string]any{}
	if ar := strings.TrimSpace(req.AspectRatio); ar != "" {
		imgConfig["aspectRatio"] = ar
	}
	if strings.EqualFold(strings.TrimSpace(req.Resolution), "2k") {
		imgConfig["imageSize"] = "2K"
	} else if strings.EqualFold(strings.TrimSpace(req.Resolution), "4k") {
		imgConfig["imageSize"] = "4K"
	} else if strings.EqualFold(strings.TrimSpace(req.Resolution), "1k") {
		imgConfig["imageSize"] = "1K"
	}
	if len(imgConfig) > 0 {
		genConfig["imageConfig"] = imgConfig
	}

	payload := map[string]any{
		"contents": []map[string]any{
			{"role": "user", "parts": parts},
		},
		"generationConfig": genConfig,
	}

	status, body, err := postImageJSON(ctx, client, endpoint, provider.Protocol, apiKey, payload)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("upstream gemini image status %d: %s", status, sanitizeImageErrorSnippet(body))
	}
	var decoded struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text       string `json:"text"`
					InlineData *struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			TotalTokenCount      int `json:"totalTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("parse gemini image response: %w", err)
	}
	var usage *UpstreamUsage
	if decoded.UsageMetadata.TotalTokenCount > 0 || decoded.UsageMetadata.PromptTokenCount > 0 {
		usage = &UpstreamUsage{
			InputTokens:  decoded.UsageMetadata.PromptTokenCount,
			OutputTokens: decoded.UsageMetadata.CandidatesTokenCount,
			TotalTokens:  decoded.UsageMetadata.TotalTokenCount,
		}
	}
	var revised string
	for _, cand := range decoded.Candidates {
		for _, part := range cand.Content.Parts {
			if part.Text != "" && revised == "" {
				revised = strings.TrimSpace(part.Text)
			}
			if part.InlineData != nil && strings.TrimSpace(part.InlineData.Data) != "" {
				mime := strings.TrimSpace(part.InlineData.MimeType)
				if mime == "" {
					mime = "image/png"
				}
				return &ImageGenResult{
					MediaURL:      "data:" + mime + ";base64," + strings.TrimSpace(part.InlineData.Data),
					RevisedPrompt: revised,
					Mode:          "live_gemini_image",
					Usage:         usage,
				}, nil
			}
		}
	}
	return nil, errors.New("gemini image response missing inlineData image")
}

// resolveProviderPollInterval picks a fast poll interval suitable for both live APIs and tests.
func resolveProviderPollInterval(provider catalog.Provider) time.Duration {
	if provider.TimeoutMS > 0 && provider.TimeoutMS < 2000 {
		return 50 * time.Millisecond
	}
	return 3 * time.Second
}
