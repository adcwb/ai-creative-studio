package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
)

func TestDashScopeStudioMediaContracts(t *testing.T) {
	const image = "data:image/png;base64,cG5n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-key" {
			t.Errorf("missing authorization")
		}
		var payload struct {
			Input      map[string]any `json:"input"`
			Parameters map[string]any `json:"parameters"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		switch r.URL.Path {
		case "/api/v1/services/aigc/image2image/image-synthesis":
			if r.Header.Get("X-DashScope-Async") != "enable" || payload.Input["base_image_url"] != image || payload.Input["mask_image_url"] != image ||
				payload.Input["function"] != "description_edit_with_mask" {
				t.Errorf("wrong inpaint payload: %+v", payload)
			}
			_, _ = w.Write([]byte(`{"output":{"task_id":"edit","task_status":"SUCCEEDED","results":[{"url":"https://cdn.example.com/edit.png"}]}}`))
		case "/api/v1/services/aigc/video-generation/video-synthesis":
			if r.Header.Get("X-DashScope-Async") != "enable" || payload.Parameters["duration"] != float64(6) {
				t.Errorf("wrong video payload: %+v", payload)
			}
			media, _ := payload.Input["media"].([]any)
			if len(media) != 1 {
				t.Errorf("missing video opening frame: %+v", payload)
			} else if frame, ok := media[0].(map[string]any); !ok || frame["type"] != "first_frame" || frame["url"] != image {
				t.Errorf("wrong opening frame: %+v", media[0])
			}
			_, _ = w.Write([]byte(`{"output":{"task_id":"video","task_status":"SUCCEEDED","video_url":"https://cdn.example.com/shot.mp4"}}`))
		case "/api/v1/services/audio/tts/SpeechSynthesizer":
			if payload.Input["voice"] != "Cherry" || payload.Input["text"] != "Hello" || payload.Input["format"] != "mp3" || payload.Input["sample_rate"] != float64(22050) || len(payload.Parameters) != 0 {
				t.Errorf("wrong voice payload: %+v", payload)
			}
			_, _ = w.Write([]byte(`{"output":{"audio":{"url":"https://cdn.example.com/shot.mp3"}}}`))
		default:
			t.Errorf("unexpected provider path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	provider := catalog.Provider{BaseURL: server.URL + "/compatible-mode/v1", Protocol: catalog.ProtocolOpenAIChat}
	req := ImageGenRequest{Prompt: "test", ReferenceURLs: []string{image}, MaskData: image}
	edited, err := GenerateMaskedImage(ctx, server.Client(), provider, "fake-key", "wanx2.1-imageedit", req)
	if err != nil || edited.MediaURL != "https://cdn.example.com/edit.png" {
		t.Fatalf("edit=%+v err=%v", edited, err)
	}
	video, err := GenerateShotVideo(ctx, server.Client(), provider, "fake-key", "wan3.0-video", req, 6, true)
	if err != nil || video != "https://cdn.example.com/shot.mp4" {
		t.Fatalf("video=%s err=%v", video, err)
	}
	voice, err := GenerateShotVoice(ctx, server.Client(), provider, "fake-key", "qwen-audio-3.0-tts-plus", "Hello", "Cherry")
	if err != nil || voice != "https://cdn.example.com/shot.mp3" {
		t.Fatalf("voice=%s err=%v", voice, err)
	}
}

func TestDashScopeVoiceNormalizationAndQwenInpaintAndHappyVideo(t *testing.T) {
	const image = "data:image/png;base64,cG5n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/compatible-mode/v1/audio/speech" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"unsupported"}}`))
			return
		}
		var payload struct {
			Model      string         `json:"model"`
			Input      map[string]any `json:"input"`
			Parameters map[string]any `json:"parameters"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		switch r.URL.Path {
		case "/api/v1/services/audio/tts/SpeechSynthesizer":
			if payload.Input["format"] != "mp3" || payload.Input["sample_rate"] != float64(22050) {
				t.Errorf("expected input.format=mp3 and input.sample_rate=22050, got %+v", payload.Input)
			}
			voiceStr, _ := payload.Input["voice"].(string)
			if voiceStr == "" {
				t.Errorf("expected non-empty voice")
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"InvalidParameter","message":"[cosyvoice:]Engine error [411]"}`))
		case "/compatible-mode/v1/audio/speech":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"unsupported"}}`))
		case "/api/v1/services/aigc/multimodal-generation/generation":
			if payload.Model == "qwen-audio-3.0-tts-plus" {
				if payload.Input["voice"] != "longanlufeng" {
					t.Errorf("expected fallback multimodal voice longanlufeng, got %v", payload.Input["voice"])
				}
				_, _ = w.Write([]byte(`{"output":{"audio":{"url":"https://cdn.example.com/fallback.mp3"}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"output":{"choices":[{"message":{"content":[{"image":"https://cdn.example.com/qwen-inpaint.png"}]}}]}}`))
		case "/api/v1/services/aigc/video-generation/video-synthesis":
			_, _ = w.Write([]byte(`{"output":{"task_id":"vid2","task_status":"SUCCEEDED","video_url":"https://cdn.example.com/happy.mp4"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	ctx := context.Background()
	provider := catalog.Provider{BaseURL: server.URL + "/compatible-mode/v1", Protocol: catalog.ProtocolOpenAIChat}
	voiceURL, err := GenerateShotVoice(ctx, server.Client(), provider, "fake-key", "qwen-audio-3.0-tts-plus", "春分雨夜", "voice_corp_narrator")
	if err != nil || voiceURL != "https://cdn.example.com/fallback.mp3" {
		t.Fatalf("voice fallback failed: url=%s err=%v", voiceURL, err)
	}
	inpainted, err := GenerateMaskedImage(ctx, server.Client(), provider, "fake-key", "qwen-image-3.0-pro", ImageGenRequest{
		Prompt:        "替换背景灯光",
		ReferenceURLs: []string{image},
		MaskData:      image,
	})
	if err != nil || inpainted.MediaURL != "https://cdn.example.com/qwen-inpaint.png" {
		t.Fatalf("qwen inpaint failed: res=%+v err=%v", inpainted, err)
	}
	vidURL, err := GenerateShotVideo(ctx, server.Client(), provider, "fake-key", "happywan", ImageGenRequest{Prompt: "test"}, 5, false)
	if err != nil || vidURL != "https://cdn.example.com/happy.mp4" {
		t.Fatalf("happywan video failed: url=%s err=%v", vidURL, err)
	}
}

func TestDashScopeVoiceCompatibleSpeechFallbackAndRetries(t *testing.T) {
	var speechCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/services/audio/tts/SpeechSynthesizer":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"InvalidParameter","message":"[cosyvoice:]Engine error [411]"}`))
		case "/compatible-mode/v1/audio/speech":
			speechCalls.Add(1)
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3\x04\x00mock-mp3-bytes"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	provider := catalog.Provider{BaseURL: server.URL + "/compatible-mode/v1", Protocol: catalog.ProtocolOpenAIChat}
	voiceURL, err := GenerateShotVoice(context.Background(), server.Client(), provider, "fake-key", "qwen-audio-3.0-tts-plus", "你好", "voice_brand_warm")
	if err != nil {
		t.Fatalf("compatible speech fallback failed: %v", err)
	}
	if !strings.HasPrefix(voiceURL, "data:audio/mpeg;base64,") || speechCalls.Load() != 1 {
		t.Fatalf("expected data:audio/mpeg;base64,... with 1 speech call, got url=%s calls=%d", voiceURL, speechCalls.Load())
	}
}

func TestDashScopeRequestRetriesAndJobResilientPoll(t *testing.T) {
	var postCalls atomic.Int32
	var pollCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/services/aigc/video-generation/video-synthesis" {
			n := postCalls.Add(1)
			if n == 1 {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"code":"BadGateway","message":"transient"}`))
				return
			}
			_, _ = w.Write([]byte(`{"output":{"task_id":"job_retry","task_status":"PENDING"}}`))
			return
		}
		if r.URL.Path == "/api/v1/tasks/job_retry" {
			n := pollCalls.Add(1)
			if n <= 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"code":"ServiceUnavailable","message":"busy"}`))
				return
			}
			_, _ = w.Write([]byte(`{"output":{"task_id":"job_retry","task_status":"SUCCEEDED","video_url":"https://cdn.example.com/ok.mp4"}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	provider := catalog.Provider{BaseURL: server.URL + "/compatible-mode/v1", Protocol: catalog.ProtocolOpenAIChat}
	out, err := dashScopeJob(context.Background(), server.Client(), provider, "fake-key", "services/aigc/video-generation/video-synthesis", map[string]any{"model": "wan3.0-video"})
	if err != nil {
		t.Fatalf("expected dashScopeJob retry + poll resilience to succeed, got %v", err)
	}
	if out.Output.VideoURL != "https://cdn.example.com/ok.mp4" {
		t.Fatalf("unexpected video URL: %s", out.Output.VideoURL)
	}
}

func TestUnknownCloneNeverUsesPreset(t *testing.T) {
	if normalizeDashScopeVoice("voc_custom") != "" {
		t.Fatal("unknown cloned voice mapped to a preset")
	}
	if got := qwenAudioTTSVoices("custom-provider-id"); len(got) != 1 || got[0] != "custom-provider-id" {
		t.Fatal(got)
	}
}

func TestMaleVoiceFallbackPoolsAreIsolatedAndDistinct(t *testing.T) {
	narratorPool := qwenAudioTTSVoices("voice_corp_narrator")
	leadPool := qwenAudioTTSVoices("voice_drama_lead")
	if len(narratorPool) == 0 || len(leadPool) == 0 {
		t.Fatal("expected non-empty male voice pools")
	}
	if narratorPool[0] == leadPool[0] {
		t.Fatalf("expected distinct primary voices for narrator (%s) and youth lead (%s)", narratorPool[0], leadPool[0])
	}
	if normalizeDashScopeVoice("voice_corp_narrator") == normalizeDashScopeVoice("voice_drama_lead") {
		t.Fatalf("expected distinct normalized voices for narrator and youth lead")
	}
	forbidden := []string{"longanhuan", "longanlingxin", "longxiaochun", "cherry"}
	for _, pool := range [][]string{narratorPool, leadPool} {
		for _, v := range pool {
			lv := strings.ToLower(v)
			for _, f := range forbidden {
				if strings.Contains(lv, f) {
					t.Fatalf("female voice %q leaked into male pool %v", v, pool)
				}
			}
		}
	}
}

func TestDashScopeVoiceMultimodalFallbackAndErrorPrecedence(t *testing.T) {
	t.Run("multimodal retries Ethan and accepts audio.data base64", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var payload struct {
				Input map[string]any `json:"input"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			switch r.URL.Path {
			case "/api/v1/services/audio/tts/SpeechSynthesizer":
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"InvalidParameter","message":"[cosyvoice:]Engine error [411]"}`))
			case "/api/v1/services/aigc/multimodal-generation/generation":
				if payload.Input["voice"] == "Ethan" {
					_, _ = w.Write([]byte(`{"output":{"audio":{"data":"UklGRg=="}}}`))
					return
				}
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"InvalidParameter","message":"voice not supported"}`))
			default:
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"InvalidParameter","message":"url error, please check url"}`))
			}
		}))
		defer server.Close()
		provider := catalog.Provider{BaseURL: server.URL + "/compatible-mode/v1", Protocol: catalog.ProtocolOpenAIChat}
		voiceURL, err := GenerateShotVoice(context.Background(), server.Client(), provider, "fake-key", "qwen-audio-3.0-tts-plus", "雨夜观星台", "voice_corp_narrator")
		if err != nil || voiceURL != "data:audio/wav;base64,UklGRg==" {
			t.Fatalf("expected data:audio/wav;base64,UklGRg==, got url=%q err=%v", voiceURL, err)
		}
	})

	t.Run("multimodal url error never masks SpeechSynthesizer error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/services/audio/tts/SpeechSynthesizer":
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"InvalidParameter","message":"[cosyvoice:]Engine error [411]"}`))
			case "/api/v1/services/aigc/multimodal-generation/generation":
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"InvalidParameter","message":"url error, please check url"}`))
			case "/compatible-mode/v1/audio/speech":
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"InvalidParameter","message":"url error, please check url"}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer server.Close()
		provider := catalog.Provider{BaseURL: server.URL + "/compatible-mode/v1", Protocol: catalog.ProtocolOpenAIChat}
		_, err := GenerateShotVoice(context.Background(), server.Client(), provider, "fake-key", "qwen-audio-3.0-tts-plus", "测试", "voice_corp_narrator")
		if err == nil || !strings.Contains(err.Error(), "Engine error [411]") {
			t.Fatalf("expected SpeechSynthesizer error, got %v", err)
		}
	})
}

func TestDashScopeTokenPlanTTSContract(t *testing.T) {
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/services/audio/tts/SpeechSynthesizer" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		var payload struct {
			Model      string         `json:"model"`
			Input      map[string]any `json:"input"`
			Parameters map[string]any `json:"parameters"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.Model != "qwen-audio-3.0-tts-plus" || payload.Input["format"] != "mp3" || payload.Input["sample_rate"] != float64(22050) || len(payload.Parameters) != 0 {
			t.Fatalf("unexpected token-plan TTS payload: %+v", payload)
		}
		voice, _ := payload.Input["voice"].(string)
		seen = append(seen, voice)
		if voice == "longshuo" {
			_, _ = w.Write([]byte(`{"output":{"audio":{"url":"https://cdn.example.com/token-plan.mp3"}}}`))
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"InvalidParameter","message":"voice not found"}`))
	}))
	defer server.Close()
	provider := catalog.Provider{BaseURL: server.URL + "/compatible-mode/v1", Protocol: catalog.ProtocolOpenAIChat}
	got, err := GenerateShotVoice(context.Background(), server.Client(), provider, "sk-sp-test", "qwen-audio-3.0-tts-plus", "春分雨夜", "voice_corp_narrator")
	if err != nil || got != "https://cdn.example.com/token-plan.mp3" {
		t.Fatalf("expected token-plan.mp3, got url=%q err=%v seen=%v", got, err, seen)
	}
	if len(seen) < 2 || seen[0] != "longanlufeng" || seen[1] != "longshuo" {
		t.Fatalf("unexpected voice order: %v", seen)
	}
}

func TestDashScopeTokenPlanASRContract(t *testing.T) {
	mode := "words"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/services/aigc/multimodal-generation/generation" {
			t.Fatalf("unexpected ASR path: %s", r.URL.Path)
		}
		var payload struct {
			Model      string         `json:"model"`
			Input      map[string]any `json:"input"`
			Parameters map[string]any `json:"parameters"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.Model != "qwen-audio-3.0-asr-flash" || payload.Parameters["format"] != "wav" {
			t.Fatalf("unexpected ASR payload: %+v", payload)
		}
		hints, _ := payload.Parameters["language_hints"].([]any)
		if len(hints) != 1 || hints[0] != "zh" {
			t.Fatalf("expected language_hints=[zh], got %+v", hints)
		}
		msgs, _ := payload.Input["messages"].([]any)
		if len(msgs) != 1 {
			t.Fatalf("expected 1 message, got %+v", payload.Input)
		}
		if mode == "words" {
			_, _ = w.Write([]byte(`{"output":{"sentence":{"text":"你好世界。","words":[{"begin_time":0,"end_time":500,"text":"你好"},{"begin_time":500,"end_time":1200,"text":"世界。"}]}},"usage":{"duration":1.2}}`))
			return
		}
		_, _ = w.Write([]byte(`{"output":{"text":"春分雨夜观星台"},"usage":{"duration":2.5}}`))
	}))
	defer server.Close()
	provider := catalog.Provider{BaseURL: server.URL + "/compatible-mode/v1", Protocol: catalog.ProtocolOpenAIChat}
	segs, err := TranscribeDashScopeASR(context.Background(), server.Client(), provider, "sk-sp-test", "qwen-audio-3.0-asr-flash", []byte("RIFFmock"), "clip.wav", "zh-CN")
	if err != nil || len(segs) != 1 || segs[0].Text != "你好世界。" || segs[0].StartMS != 0 || segs[0].EndMS != 1200 {
		t.Fatalf("unexpected word-timed ASR segments: %+v err=%v", segs, err)
	}
	mode = "text"
	segs2, err := TranscribeDashScopeASR(context.Background(), server.Client(), provider, "sk-sp-test", "qwen-audio-3.0-asr-flash", []byte("RIFFmock"), "clip.wav", "zh-CN")
	if err != nil || len(segs2) != 1 || segs2[0].Text != "春分雨夜观星台" || segs2[0].EndMS != 2500 {
		t.Fatalf("unexpected plain-text ASR segments: %+v err=%v", segs2, err)
	}
}
