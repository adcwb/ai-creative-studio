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

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

// GenerateOpenAISpeech calls POST {base}/audio/speech and returns an audio data URI.
func GenerateOpenAISpeech(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	text string,
	voice string,
	speed float64,
) (*MediaGenResult, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	if base == "" {
		return nil, errors.New("audio provider base_url empty")
	}
	endpoint := base + "/audio/speech"
	if err := netguard.ValidateOutboundEndpoint(endpoint); err != nil {
		return nil, err
	}
	if speed <= 0 {
		speed = 1.0
	}
	if speed < 0.25 {
		speed = 0.25
	}
	if speed > 4.0 {
		speed = 4.0
	}
	trimmedVoice := strings.TrimSpace(voice)
	switch strings.ToLower(trimmedVoice) {
	case "voice_corp_narrator", "voice_drama_hero", "voice_drama_lead":
		voice = "onyx"
	case "voice_brand_warm":
		voice = "nova"
	case "":
		voice = "alloy"
	default:
		if strings.HasPrefix(strings.ToLower(trimmedVoice), "voice_") {
			voice = "alloy"
		} else {
			voice = trimmedVoice
		}
	}
	raw, err := json.Marshal(map[string]any{
		"model":           modelCode,
		"input":           text,
		"voice":           voice,
		"speed":           speed,
		"response_format": "mp3",
	})
	if err != nil {
		return nil, err
	}
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	applyProviderAuthHeaders(req, provider.Protocol, apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	const maxAudioBytes = 32 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAudioBytes+1))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("audio speech HTTP %d: %s", resp.StatusCode, sanitizeImageErrorSnippet(body))
	}
	if len(body) == 0 || len(body) > maxAudioBytes {
		return nil, errors.New("audio speech response empty or exceeds 32 MiB")
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if ct == "" || !strings.HasPrefix(ct, "audio/") {
		ct = "audio/mpeg"
	}
	return &MediaGenResult{
		MediaURL: "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(body),
	}, nil
}

// TranscribeOpenAIAudio calls POST {base}/audio/transcriptions (multipart verbose_json).
func TranscribeOpenAIAudio(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	audioBytes []byte,
	filename string,
	language string,
) ([]audio.TranscriptSegment, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	if base == "" {
		return nil, errors.New("asr provider base_url empty")
	}
	endpoint := base + "/audio/transcriptions"
	if err := netguard.ValidateOutboundEndpoint(endpoint); err != nil {
		return nil, err
	}
	if len(audioBytes) == 0 {
		return nil, errors.New("asr input audio is empty")
	}
	if strings.TrimSpace(filename) == "" {
		filename = "audio.mp3"
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("model", modelCode)
	_ = mw.WriteField("response_format", "verbose_json")
	if strings.TrimSpace(language) != "" {
		lang := strings.Split(strings.TrimSpace(language), "-")[0]
		_ = mw.WriteField("language", lang)
	}
	hdr := make(textproto.MIMEHeader)
	hdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, filename))
	hdr.Set("Content-Type", http.DetectContentType(audioBytes))
	part, err := mw.CreatePart(hdr)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(audioBytes); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	applyProviderAuthHeaders(req, provider.Protocol, apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("audio transcription HTTP %d: %s", resp.StatusCode, sanitizeImageErrorSnippet(body))
	}
	var decoded struct {
		Text     string  `json:"text"`
		Duration float64 `json:"duration"`
		Segments []struct {
			ID    int     `json:"id"`
			Start float64 `json:"start"`
			End   float64 `json:"end"`
			Text  string  `json:"text"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("parse transcription response: %w", err)
	}
	out := make([]audio.TranscriptSegment, 0, len(decoded.Segments))
	for i, seg := range decoded.Segments {
		text := strings.TrimSpace(seg.Text)
		if text == "" {
			continue
		}
		startMS := int(seg.Start * 1000)
		endMS := int(seg.End * 1000)
		if startMS < 0 {
			startMS = 0
		}
		if endMS <= startMS {
			endMS = startMS + 1000
		}
		out = append(out, audio.TranscriptSegment{
			ID:      fmt.Sprintf("seg_%d", i+1),
			Text:    text,
			StartMS: startMS,
			EndMS:   endMS,
		})
	}
	if len(out) == 0 && strings.TrimSpace(decoded.Text) != "" {
		endMS := int(decoded.Duration * 1000)
		if endMS <= 0 {
			endMS = 3000
		}
		out = append(out, audio.TranscriptSegment{
			ID:      "seg_1",
			Text:    strings.TrimSpace(decoded.Text),
			StartMS: 0,
			EndMS:   endMS,
		})
	}
	return out, nil
}

// GenerateProviderAudioFX calls POST {base}/audio/generations for cloud/HTTP BGM & SFX generation models.
func GenerateProviderAudioFX(
	ctx context.Context,
	client *http.Client,
	provider catalog.Provider,
	apiKey string,
	modelCode string,
	kind, style, prompt string,
	durationSec float64,
) (*MediaGenResult, error) {
	base := normalizeProviderBaseURL(provider.BaseURL)
	if base == "" {
		return nil, errors.New("audio fx provider base_url empty")
	}
	endpoint := base + "/audio/generations"
	if err := netguard.ValidateOutboundEndpoint(endpoint); err != nil {
		return nil, err
	}
	payload := map[string]any{
		"model":        modelCode,
		"prompt":       prompt,
		"kind":         kind,
		"style":        style,
		"duration_sec": durationSec,
	}
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Minute}
	}
	status, body, err := doJSONProviderCall(ctx, client, http.MethodPost, endpoint, provider.Protocol, apiKey, payload)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("audio generations HTTP %d: %s", status, sanitizeImageErrorSnippet(body))
	}
	var decoded struct {
		AudioURL    string `json:"audio_url"`
		MediaURL    string `json:"media_url"`
		OutputURL   string `json:"output_url"`
		AudioBase64 string `json:"audio_base64"`
		MimeType    string `json:"mime_type"`
		Data        []struct {
			URL     string `json:"url"`
			B64JSON string `json:"b64_json"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, err
	}
	for _, u := range []string{decoded.AudioURL, decoded.MediaURL, decoded.OutputURL} {
		if trimmed := strings.TrimSpace(u); trimmed != "" {
			return &MediaGenResult{MediaURL: trimmed}, nil
		}
	}
	if strings.TrimSpace(decoded.AudioBase64) != "" {
		mt := strings.TrimSpace(decoded.MimeType)
		if mt == "" {
			mt = "audio/wav"
		}
		return &MediaGenResult{MediaURL: "data:" + mt + ";base64," + strings.TrimSpace(decoded.AudioBase64)}, nil
	}
	if len(decoded.Data) > 0 {
		if u := strings.TrimSpace(decoded.Data[0].URL); u != "" {
			return &MediaGenResult{MediaURL: u}, nil
		}
		if b := strings.TrimSpace(decoded.Data[0].B64JSON); b != "" {
			return &MediaGenResult{MediaURL: "data:audio/mpeg;base64," + b}, nil
		}
	}
	return nil, errors.New("audio generations response missing audio output")
}
