package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/mediaengine/ffmpeg"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/providers"
)

type fakeWorkerStore struct {
	queued    []*catalog.Task
	renewed   bool
	completed []catalogapp.CompleteTaskInput
}

type cutoutTestTransport func(*http.Request) (*http.Response, error)

func (f cutoutTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestQwenCutoutUsesProviderBudgetRatherThanSharedClientDeadline(t *testing.T) {
	client := &http.Client{Timeout: 180 * time.Second, Transport: cutoutTestTransport(func(req *http.Request) (*http.Response, error) {
		deadline, ok := req.Context().Deadline()
		if !ok || time.Until(deadline) < 4*time.Minute {
			t.Fatalf("unexpected cutout deadline: %v", deadline)
		}
		if !strings.HasSuffix(req.URL.Path, "/multimodal-generation/generation") {
			t.Fatalf("unexpected edit endpoint: %s", req.URL.Path)
		}
		return nil, context.DeadlineExceeded
	})}
	_, err := generateQwenCutout(context.Background(), client, catalog.Provider{
		BaseURL: "https://token-plan.cn-beijing.maas.aliyuncs.com/api/v1", TimeoutMS: 180000,
	}, "test", "qwen-image-3.0-pro", providers.ImageGenRequest{
		ReferenceURLs: []string{"https://example.com/reference.png"},
	})
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "等待百炼图像编辑响应超时") ||
		strings.Contains(err.Error(), "aliyuncs.com") {
		t.Fatalf("unexpected cutout error: %v", err)
	}
	if client.Timeout != 180*time.Second {
		t.Fatal("cutout changed the shared HTTP client")
	}
}

func (f *fakeWorkerStore) ClaimNextTask(_ context.Context, _ string, _ time.Duration, _ time.Time) (*catalog.Task, error) {
	if len(f.queued) == 0 {
		return nil, nil
	}
	next := f.queued[0]
	f.queued = f.queued[1:]
	return next, nil
}

func (f *fakeWorkerStore) RenewTaskLease(context.Context, string, string, time.Duration, time.Time) error {
	f.renewed = true
	return nil
}

func (f *fakeWorkerStore) CompleteTask(_ context.Context, input catalogapp.CompleteTaskInput, _ time.Time) error {
	f.completed = append(f.completed, input)
	return nil
}

func (f *fakeWorkerStore) ReclaimExpiredLeases(context.Context, time.Time) (int, error) {
	return 0, nil
}

func TestWorkerConcurrencyBounds(t *testing.T) {
	for _, v := range []string{"-1", "0", "17", "1.5", "x", "9999999999999999999999"} {
		if _, e := workerConcurrency(v); e == nil {
			t.Fatalf("accepted %q", v)
		}
	}
	for v, want := range map[string]int{"": 2, "1": 1, "16": 16} {
		got, e := workerConcurrency(v)
		if e != nil || got != want {
			t.Fatalf("%q %d %v", v, got, e)
		}
	}
}

func TestWorkerClaimsRenewsAndCompletesTask(t *testing.T) {
	store := &fakeWorkerStore{
		queued: []*catalog.Task{
			{ID: "tsk_101", WorkspaceID: "ws_demo", SlotCode: "canvas.image_fast"},
		},
	}
	worked, err := processNextTask(context.Background(), store, time.Now().UTC())
	if err != nil || !worked {
		t.Fatalf("processNextTask failed: worked=%v err=%v", worked, err)
	}
	if !store.renewed || len(store.completed) != 1 || store.completed[0].Succeeded || store.completed[0].ErrorCode != "slot_not_implemented" || store.completed[0].Usage.ModelID != "" {
		t.Fatalf("expected missing executor failure without usage, got %+v", store)
	}
}

type fakeExecutionResolver struct {
	slot *catalogapp.ResolvedSlotExecution
	err  error
}

func (f *fakeExecutionResolver) ResolveTaskExecution(context.Context, string, *string) (*catalogapp.ResolvedSlotExecution, error) {
	return f.slot, f.err
}

func TestWorkerLiveImageExecutionSuccessAndFailure(t *testing.T) {
	t.Run("success records media_url and output_url", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"data":[{"url":"https://cdn.example.com/generated-1.png"}]}`))
		}))
		defer srv.Close()

		store := &fakeWorkerStore{
			queued: []*catalog.Task{
				{
					ID:          "tsk_img_live",
					WorkspaceID: "ws_demo",
					SlotCode:    "canvas.image_fast",
					Payload: map[string]any{
						"prompt":       "极简钛金属音响",
						"aspect_ratio": "16:9",
						"resolution":   "1k",
					},
				},
			},
		}
		resolver := &fakeExecutionResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode:   "canvas.image_fast",
				Provider:   catalog.Provider{Protocol: catalog.ProtocolOpenAIChat, BaseURL: srv.URL + "/v1"},
				APIKey:     "sk-live-test",
				Model:      catalog.Model{ModelCode: "qwen-image-3.0-pro"},
				Capability: catalog.ModelCapability{Modality: catalog.ModalityImageGeneration},
			},
		}
		executor := buildLiveTaskExecutor(resolver, srv.Client())
		worked, err := processNextTaskWithExecutor(context.Background(), store, executor, time.Now().UTC())
		if err != nil || !worked {
			t.Fatalf("processNextTaskWithExecutor failed: worked=%v err=%v", worked, err)
		}
		if len(store.completed) != 1 || !store.completed[0].Succeeded {
			t.Fatalf("expected succeeded completion, got %+v", store.completed)
		}
		res := store.completed[0].Result
		if res["media_url"] != "https://cdn.example.com/generated-1.png" || res["output_url"] != "https://cdn.example.com/generated-1.png" {
			t.Fatalf("unexpected task result: %+v", res)
		}
	})

	t.Run("upstream error marks task failed", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		store := &fakeWorkerStore{
			queued: []*catalog.Task{
				{
					ID:          "tsk_img_fail",
					WorkspaceID: "ws_demo",
					SlotCode:    "canvas.image_fast",
					Payload:     map[string]any{"prompt": "test failure"},
				},
			},
		}
		resolver := &fakeExecutionResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode:   "canvas.image_fast",
				Provider:   catalog.Provider{Protocol: catalog.ProtocolOpenAIChat, BaseURL: srv.URL + "/v1"},
				APIKey:     "sk-live-test",
				Model:      catalog.Model{ModelCode: "qwen-image-3.0-pro"},
				Capability: catalog.ModelCapability{Modality: catalog.ModalityImageGeneration},
			},
		}
		executor := buildLiveTaskExecutor(resolver, srv.Client())
		worked, err := processNextTaskWithExecutor(context.Background(), store, executor, time.Now().UTC())
		if err != nil || !worked {
			t.Fatalf("expected clean failure handling, got worked=%v err=%v", worked, err)
		}
		if len(store.completed) != 1 || store.completed[0].Succeeded {
			t.Fatalf("expected Succeeded=false on upstream failure, got %+v", store.completed)
		}
		if store.completed[0].ErrorCode != "upstream_generation_failed" || store.completed[0].Usage.ModelID != "" {
			t.Fatalf("unexpected ErrorCode: %q", store.completed[0].ErrorCode)
		}
	})

	t.Run("encrypted credential without worker KEK fails visibly instead of returning bin stub", func(t *testing.T) {
		store := &fakeWorkerStore{
			queued: []*catalog.Task{
				{
					ID:          "tsk_img_nokek",
					WorkspaceID: "ws_demo",
					SlotCode:    "canvas.image_fast",
					Payload:     map[string]any{"prompt": "test missing kek"},
				},
			},
		}
		resolver := &fakeExecutionResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode: "canvas.image_fast",
				Provider: catalog.Provider{
					Protocol:      catalog.ProtocolOpenAIChat,
					BaseURL:       "https://dashscope.aliyuncs.com/compatible-mode/v1",
					HasCredential: true,
				},
				APIKey:     "",
				Model:      catalog.Model{ModelCode: "qwen-image-3.0-pro"},
				Capability: catalog.ModelCapability{Modality: catalog.ModalityImageGeneration},
			},
		}
		executor := buildLiveTaskExecutor(resolver, http.DefaultClient)
		worked, err := processNextTaskWithExecutor(context.Background(), store, executor, time.Now().UTC())
		if err != nil || !worked {
			t.Fatalf("expected clean failure handling, got worked=%v err=%v", worked, err)
		}
		if len(store.completed) != 1 || store.completed[0].Succeeded {
			t.Fatalf("expected Succeeded=false when KEK missing, got %+v", store.completed)
		}
		if store.completed[0].ErrorCode != "upstream_generation_failed" || store.completed[0].Usage.ModelID != "" {
			t.Fatalf("unexpected ErrorCode: %q", store.completed[0].ErrorCode)
		}
		if !strings.Contains(store.completed[0].ErrorMessage, "STUDIO_KEK_BASE64") {
			t.Fatalf("expected ErrorMessage to mention STUDIO_KEK_BASE64, got %q", store.completed[0].ErrorMessage)
		}
		if store.completed[0].Result != nil {
			t.Fatalf("expected no stub result on KEK failure, got %+v", store.completed[0].Result)
		}
	})

	t.Run("persists generated image into blob store and handles image.prompt_enhance via LLM", func(t *testing.T) {
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/images/generations":
				_, _ = w.Write([]byte(`{"data":[{"url":"` + srv.URL + `/upstream/rendered.png"}]}`))
			case "/upstream/rendered.png":
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nmock-image-bytes"))
			case "/v1/chat/completions":
				_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"增强后的画面提示词：拉丝钛金属旗舰耳机，柔光棚拍，85mm微距"}}]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		localStore, err := blob.NewLocalStore(t.TempDir())
		if err != nil {
			t.Fatalf("NewLocalStore failed: %v", err)
		}

		store := &fakeWorkerStore{
			queued: []*catalog.Task{
				{
					ID:          "tsk_img_s3",
					WorkspaceID: "ws_demo",
					SlotCode:    "canvas.image_fast",
					Payload:     map[string]any{"prompt": "极简耳机"},
				},
			},
		}
		resolver := &fakeExecutionResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode:   "canvas.image_fast",
				Provider:   catalog.Provider{Protocol: catalog.ProtocolOpenAIChat, BaseURL: srv.URL + "/v1"},
				APIKey:     "sk-live-test",
				Model:      catalog.Model{ModelCode: "qwen-image-3.0-pro"},
				Capability: catalog.ModelCapability{Modality: catalog.ModalityImageGeneration},
			},
		}
		executor := buildLiveTaskExecutorWithStore(resolver, srv.Client(), localStore, "s3")
		worked, err := processNextTaskWithExecutor(context.Background(), store, executor, time.Now().UTC())
		if err != nil || !worked {
			t.Fatalf("processNextTaskWithExecutor failed: worked=%v err=%v", worked, err)
		}
		res := store.completed[0].Result
		if res["media_url"] != "/api/v1/media/outputs/ws_demo/tsk_img_s3.png" {
			t.Fatalf("expected persisted media_url, got %+v", res)
		}
		if res["storage_backend"] != "s3" || res["storage_key"] != "outputs/ws_demo/tsk_img_s3.png" {
			t.Fatalf("expected s3 storage metadata, got %+v", res)
		}

		// image.prompt_enhance (ModalityTextChat) routes to LLM prompt enhancer, not image generator.
		enhanceResolver := &fakeExecutionResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode:   "image.prompt_enhance",
				Provider:   catalog.Provider{Protocol: catalog.ProtocolOpenAIChat, BaseURL: srv.URL + "/v1"},
				APIKey:     "sk-live-test",
				Model:      catalog.Model{ModelCode: "qwen-plus"},
				Capability: catalog.ModelCapability{Modality: catalog.ModalityTextChat},
			},
		}
		enhanceOut, _, enhanceErr := buildLiveTaskExecutorWithStore(enhanceResolver, srv.Client(), localStore, "s3")(
			context.Background(),
			&catalog.Task{ID: "tsk_enh", SlotCode: "image.prompt_enhance", Payload: map[string]any{"prompt": "极简耳机"}},
		)
		if enhanceErr != nil || enhanceOut == nil {
			t.Fatalf("expected image.prompt_enhance to return enhanced_prompt, got out=%+v err=%v", enhanceOut, enhanceErr)
		}
		if enhanceOut["enhanced_prompt"] != "增强后的画面提示词：拉丝钛金属旗舰耳机，柔光棚拍，85mm微距" || enhanceOut["mode"] != "live_prompt_enhance" {
			t.Fatalf("unexpected prompt enhance result: %+v", enhanceOut)
		}
		if _, hasMedia := enhanceOut["media_url"]; hasMedia {
			t.Fatalf("prompt enhance should not produce media_url, got %+v", enhanceOut)
		}
	})

	t.Run("retries transient image download failure and fails task when persistence keeps failing", func(t *testing.T) {
		var attempts int
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/images/generations":
				_, _ = w.Write([]byte(`{"data":[{"url":"` + srv.URL + `/upstream/flaky.png"}]}`))
			case "/upstream/flaky.png":
				attempts++
				if attempts == 1 {
					w.WriteHeader(http.StatusBadGateway)
					return
				}
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nretried-bytes"))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		localStore, err := blob.NewLocalStore(t.TempDir())
		if err != nil {
			t.Fatalf("NewLocalStore failed: %v", err)
		}
		store := &fakeWorkerStore{
			queued: []*catalog.Task{
				{
					ID:          "tsk_img_retry",
					WorkspaceID: "ws_demo",
					SlotCode:    "canvas.image_fast",
					Payload:     map[string]any{"prompt": "retry check"},
				},
			},
		}
		resolver := &fakeExecutionResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode:   "canvas.image_fast",
				Provider:   catalog.Provider{Protocol: catalog.ProtocolOpenAIChat, BaseURL: srv.URL + "/v1"},
				APIKey:     "sk-live-test",
				Model:      catalog.Model{ModelCode: "qwen-image-3.0-pro"},
				Capability: catalog.ModelCapability{Modality: catalog.ModalityImageGeneration},
			},
		}
		executor := buildLiveTaskExecutorWithStore(resolver, srv.Client(), localStore, "local")
		worked, err := processNextTaskWithExecutor(context.Background(), store, executor, time.Now().UTC())
		if err != nil || !worked || len(store.completed) != 1 || !store.completed[0].Succeeded {
			t.Fatalf("expected retry recovery to succeed, got worked=%v err=%v completed=%+v", worked, err, store.completed)
		}
		if store.completed[0].Result["media_url"] != "/api/v1/media/outputs/ws_demo/tsk_img_retry.png" || attempts != 2 {
			t.Fatalf("expected 2 attempts and /api/v1/media url, attempts=%d res=%+v", attempts, store.completed[0].Result)
		}

		// When all retries fail with blobStore configured, task must fail instead of falling back to expiring upstream URL.
		failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/images/generations" {
				_, _ = w.Write([]byte(`{"data":[{"url":"https://127.0.0.1:1/never.png"}]}`))
				return
			}
			w.WriteHeader(http.StatusBadGateway)
		}))
		defer failSrv.Close()
		failStore := &fakeWorkerStore{
			queued: []*catalog.Task{
				{
					ID:          "tsk_img_persist_fail",
					WorkspaceID: "ws_demo",
					SlotCode:    "canvas.image_fast",
					Payload:     map[string]any{"prompt": "fail persist"},
				},
			},
		}
		failResolver := &fakeExecutionResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode:   "canvas.image_fast",
				Provider:   catalog.Provider{Protocol: catalog.ProtocolOpenAIChat, BaseURL: failSrv.URL + "/v1"},
				APIKey:     "sk-live-test",
				Model:      catalog.Model{ModelCode: "qwen-image-3.0-pro"},
				Capability: catalog.ModelCapability{Modality: catalog.ModalityImageGeneration},
			},
		}
		failExec := buildLiveTaskExecutorWithStore(failResolver, failSrv.Client(), localStore, "local")
		if _, err := processNextTaskWithExecutor(context.Background(), failStore, failExec, time.Now().UTC()); err != nil {
			t.Fatalf("processNextTaskWithExecutor failed: %v", err)
		}
		if len(failStore.completed) != 1 || failStore.completed[0].Succeeded {
			t.Fatalf("expected task to fail instead of saving upstream_fallback, got %+v", failStore.completed)
		}
	})

	t.Run("Audio Studio audio.tts_clone without extra.kind invokes live TTS and expired claimCtx still completes task", func(t *testing.T) {
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/services/audio/tts/SpeechSynthesizer":
				_, _ = w.Write([]byte(`{"output":{"audio":{"url":"` + srv.URL + `/upstream/voice.mp3"}}}`))
			case "/upstream/voice.mp3":
				w.Header().Set("Content-Type", "audio/mpeg")
				_, _ = w.Write([]byte("ID3\x03\x00\x00\x00\x00\x00\x00mock-mp3"))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		localStore, err := blob.NewLocalStore(t.TempDir())
		if err != nil {
			t.Fatalf("NewLocalStore failed: %v", err)
		}
		store := &fakeWorkerStore{
			queued: []*catalog.Task{
				{
					ID:          "tsk_audio_studio",
					WorkspaceID: "ws_demo",
					SlotCode:    "audio.tts_clone",
					Payload: map[string]any{
						"prompt": "春分雨夜，星图微亮。",
						"extra": map[string]any{
							"voice_id": "voice_corp_narrator",
						},
					},
				},
			},
		}
		resolver := &fakeExecutionResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode:   "audio.tts_clone",
				Provider:   catalog.Provider{Protocol: catalog.ProtocolOpenAIChat, BaseURL: srv.URL + "/compatible-mode/v1"},
				APIKey:     "sk-live-test",
				Model:      catalog.Model{ModelCode: "qwen-audio-3.0-tts-plus"},
				Capability: catalog.ModelCapability{Modality: catalog.ModalityAudioTTS},
			},
		}
		executor := buildLiveTaskExecutorWithStore(resolver, srv.Client(), localStore, "local")
		worked, err := processNextTaskWithExecutor(context.Background(), store, executor, time.Now().UTC())
		if err != nil || !worked || len(store.completed) != 1 || !store.completed[0].Succeeded {
			t.Fatalf("expected live TTS success without extra.kind, worked=%v err=%v completed=%+v", worked, err, store.completed)
		}
		if store.completed[0].Result["output_url"] != "/api/v1/media/outputs/ws_demo/tsk_audio_studio.mp3" {
			t.Fatalf("unexpected audio output_url: %+v", store.completed[0].Result)
		}

		// Expired claim context still marks failed task in store via context.WithoutCancel
		expiredCtx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		timeoutStore := &fakeWorkerStore{
			queued: []*catalog.Task{{ID: "tsk_timeout", WorkspaceID: "ws_demo", SlotCode: "editor.render_mp4"}},
		}
		if worked2, err2 := processNextTaskWithExecutor(expiredCtx, timeoutStore, executor, time.Now().UTC()); err2 != nil || !worked2 || len(timeoutStore.completed) != 1 || timeoutStore.completed[0].Succeeded {
			t.Fatalf("expected clean failure completion even on expired claimCtx, worked=%v err=%v completed=%+v", worked2, err2, timeoutStore.completed)
		}

		// Data URI audio persistence works directly without network fetch
		dataInfo, dataErr := persistGeneratedMedia(context.Background(), srv.Client(), localStore, "ws_demo", "tsk_data_mp3", "data:audio/mpeg;base64,SUQzBAA=", "audio")
		if dataErr != nil || dataInfo.Key != "outputs/ws_demo/tsk_data_mp3.mp3" {
			t.Fatalf("persistGeneratedMedia data URI failed: info=%+v err=%v", dataInfo, dataErr)
		}
	})
}

func TestWorkerRecordsRealUsageMetricsInLedger(t *testing.T) {
	store := &fakeWorkerStore{
		queued: []*catalog.Task{
			{ID: "tsk_usage_1", WorkspaceID: "ws_1", SlotCode: "canvas.image_fast"},
		},
	}
	exec := func(_ context.Context, _ *catalog.Task) (map[string]any, int, error) {
		return map[string]any{
			"media_url": "/api/v1/media/outputs/ws_1/tsk_usage_1.png",
			"usage": map[string]any{
				"input_tokens":     150,
				"output_tokens":    320,
				"total_tokens":     470,
				"duration_seconds": 4.5,
			},
		}, 1234, nil
	}
	worked, err := processNextTaskWithExecutor(context.Background(), store, exec, time.Now().UTC())
	if err != nil || !worked || len(store.completed) != 1 {
		t.Fatalf("expected completed task, worked=%v err=%v completed=%+v", worked, err, store.completed)
	}
	u := store.completed[0].Usage
	if u.InputTokens != 150 || u.OutputTokens != 320 || u.MediaSeconds != 4.5 || u.LatencyMS != 1234 {
		t.Fatalf("unexpected UsageRecord: %+v", u)
	}
}

func TestRejectInvalidArtifacts(t *testing.T) {
	for _, tc := range []struct {
		slot   string
		result map[string]any
		code   string
	}{
		{"unknown", nil, "slot_not_implemented"},
		{"editor.render_mp4", map[string]any{"media_url": "  "}, "empty_artifact"},
		{"audio.tts_clone", map[string]any{"mode": "loopback_contract", "media_url": "https://example.org/a.mp3"}, "invalid_artifact"},
		{"audio.asr_transcribe", map[string]any{"media_url": "https://example.org/a.mp3"}, "empty_artifact"},
	} {
		capID := "cap"
		queue := &fakeWorkerStore{queued: []*catalog.Task{{ID: "task", SlotCode: tc.slot, CapabilityID: &capID}}}
		_, err := processNextTaskWithExecutor(context.Background(), queue, func(context.Context, *catalog.Task) (map[string]any, int, error) { return tc.result, 0, nil }, time.Now())
		if err != nil || len(queue.completed) != 1 {
			t.Fatalf("completion failed: %v", err)
		}
		got := queue.completed[0]
		if got.Succeeded || got.ErrorCode != tc.code || got.Usage.ModelID != "" {
			t.Fatalf("invalid completion: %+v", got)
		}
	}
}

func TestSpeechGatewayResults(t *testing.T) {
	for _, tc := range []struct {
		body  string
		valid bool
	}{
		{`{"mode":"loopback_contract","segments":[]}`, false},
		{`{"mode":"live"}`, false},
		{`{"mode":"live","segments":[{"start_ms":300,"end_ms":10}]}`, false},
		{`{"mode":"funasr_live","segments":[]}`, true},
		{`{"mode":"funasr_live","segments":[{"id":"seg","text":"hello","start_ms":100,"end_ms":300}]}`, true},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/source.mp4" {
				_, _ = w.Write([]byte("source media"))
				return
			}
			if r.URL.Path != "/v1/tasks/dispatch" || r.Method != "POST" {
				t.Errorf("unexpected %s %s", r.Method, r.URL)
			}
			_, _ = w.Write([]byte(tc.body))
		}))
		resolver := &fakeExecutionResolver{slot: &catalogapp.ResolvedSlotExecution{Provider: catalog.Provider{BaseURL: srv.URL}}}
		task := &catalog.Task{SlotCode: "audio.asr_transcribe", Payload: map[string]any{"extra": map[string]any{"source_media_url": srv.URL + "/source.mp4"}}}
		res, _, err := buildLiveTaskExecutor(resolver, srv.Client())(context.Background(), task)
		srv.Close()
		if (err == nil) != tc.valid {
			t.Fatalf("result %v error %v", res, err)
		}
		if tc.valid {
			if code, _ := invalidArtifact(task.SlotCode, res); code != "" {
				t.Fatal(code)
			}
		}
	}
}

type editedProject struct{ current editor.Project }

func (p editedProject) GetProject(context.Context, string) (*editor.Project, error) {
	return &p.current, nil
}

func TestWorkerRendersSubmittedTimeline(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip(bin + " unavailable")
		}
	}
	ctx := context.Background()
	store, err := blob.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var pngData bytes.Buffer
	if err = png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	if _, err = store.PutStream(ctx, "assets/ws/start.png", &pngData, "image/png"); err != nil {
		t.Fatal(err)
	}
	p := editor.Project{ID: "p", Title: "At submission", WorkspaceID: "ws", Width: 320, Height: 180, FPS: 25, Tracks: []editor.TimelineTrack{
		{Kind: editor.TrackVideo, Clips: []editor.TimelineClip{{MediaURL: "/api/v1/media/assets/ws/start.png", DurationMS: 1200}}},
		{Kind: editor.TrackSubtitle, Clips: []editor.TimelineClip{{Text: "Hello", DurationMS: 900}}},
	}}
	current := p
	current.Tracks = nil
	task := &catalog.Task{ID: "film", WorkspaceID: "ws", SlotCode: "editor.render_mp4", Attempt: 1}
	result, _, err := executeEditorRenderMP4(ctx, nil, store, "local", editedProject{current}, task, map[string]any{"project_id": "p", "project": p})
	if err != nil {
		t.Fatal(err)
	}
	if result["probe"].(ffmpeg.ProbeSummary).DurationMS < 1100 {
		t.Fatal(result)
	}
	key := result["storage_key"].(string)
	if obj, err := store.Stat(ctx, key); err != nil || obj.SizeBytes < 100 {
		t.Fatalf("missing render: %+v %v", obj, err)
	}
}

func TestLocalSoundTaskPersistsStereoWAV(t *testing.T) {
	store, err := blob.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	execute := buildLiveTaskExecutorWithStore(nil, http.DefaultClient, store, "local")
	for _, kind := range []string{"bgm", "sfx"} {
		task := &catalog.Task{ID: kind, WorkspaceID: "ws_local", SlotCode: "audio.sfx_generate",
			Payload: map[string]any{"prompt": "test", "extra": map[string]any{"kind": kind, "duration_sec": 16.0}}}
		result, _, err := execute(context.Background(), task)
		if err != nil || result["mode"] != "procedural_wav" {
			t.Fatalf("synthesis failed: %v %+v", err, result)
		}
		if gotMS, _ := result["duration_ms"].(int); gotMS != 16000 {
			t.Fatalf("expected duration_ms=16000, got %+v", result["duration_ms"])
		}
		stream, err := store.GetStream(context.Background(), result["storage_key"].(string))
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(stream)
		stream.Close()
		if err != nil || len(data) != 44+16*24000*4 || http.DetectContentType(data) != "audio/wave" || bytes.Count(data[44:], []byte{0}) == len(data)-44 {
			t.Fatalf("invalid %s wav: %d bytes, %s, %v", kind, len(data), http.DetectContentType(data), err)
		}
		if got := probeAudioDurationMS(context.Background(), data, ".wav"); got != 16000 {
			t.Fatalf("expected probeAudioDurationMS=16000, got %d", got)
		}
	}
}
