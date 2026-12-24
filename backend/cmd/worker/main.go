// worker executes durable PostgreSQL jobs independently of the HTTP API.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/compute"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/einort"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/envelope"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/postgres"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/providers"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/deployconfig"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/diagnostics"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/jobqueue"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/servicehost"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/tracing"
	"github.com/jackc/pgx/v5/stdlib"
)

// TaskLeaseStore defines the durable PG queue operations invoked by worker goroutines.
type TaskLeaseStore interface {
	ClaimNextTask(ctx context.Context, leaseToken string, leaseTTL time.Duration, now time.Time) (*catalog.Task, error)
	RenewTaskLease(ctx context.Context, taskID, leaseToken string, leaseTTL time.Duration, now time.Time) error
	CompleteTask(ctx context.Context, input catalogapp.CompleteTaskInput, now time.Time) error
	ReclaimExpiredLeases(ctx context.Context, now time.Time) (int, error)
}

func main() {
	diagnostics.Configure("worker")
	if err := diagnostics.Invoke(context.Background(), "startup_error", func() error {
		return servicehost.Run("CreativeStudioWorker", run)
	}); err != nil {
		os.Exit(1)
	}
}

func randomLeaseToken() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return "lease_" + hex.EncodeToString(buf)
}

// TaskExecutor executes a claimed task against live providers/compute engines when available.
// Missing executors and empty results are terminal failures.
type TaskExecutor func(ctx context.Context, task *catalog.Task) (result map[string]any, latencyMS int, err error)

// processNextTask claims one queued/expired task, renews its lease, and commits result + usage ledger.
func processNextTask(ctx context.Context, store TaskLeaseStore, now time.Time) (bool, error) {
	return processNextTaskWithExecutor(ctx, store, nil, now)
}

func processNextTaskWithExecutor(ctx context.Context, store TaskLeaseStore, executor TaskExecutor, now time.Time) (bool, error) {
	leaseToken := randomLeaseToken()
	task, err := store.ClaimNextTask(ctx, leaseToken, 5*time.Minute, now)
	if err != nil || task == nil {
		return false, err
	}

	if err := store.RenewTaskLease(ctx, task.ID, leaseToken, 5*time.Minute, now); err != nil {
		return true, err
	}

	modelID := ""
	if task.CapabilityID != nil {
		modelID = *task.CapabilityID
	}

	if executor != nil {
		execCtx, cancel := context.WithCancel(ctx)
		leaseDone := make(chan struct{})
		go func() {
			defer close(leaseDone)
			tick := time.NewTicker(time.Minute)
			defer tick.Stop()
			for {
				select {
				case <-execCtx.Done():
					return
				case now := <-tick.C:
					if err := store.RenewTaskLease(execCtx, task.ID, leaseToken, 5*time.Minute, now); err != nil {
						cancel()
						return
					}
				}
			}
		}()
		res, latencyMS, execErr := executor(execCtx, task)
		cancel()
		<-leaseDone
		if latencyMS <= 0 {
			latencyMS = 0
		}
		completeCtx, completeCancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer completeCancel()
		if execErr == nil {
			if code, message := invalidArtifact(task.SlotCode, res); code != "" {
				return true, store.CompleteTask(completeCtx, catalogapp.CompleteTaskInput{TaskID: task.ID, LeaseToken: leaseToken, ErrorCode: code, ErrorMessage: message}, now.Add(time.Duration(latencyMS)*time.Millisecond))
			}
		}
		if execErr != nil {
			completeErr := store.CompleteTask(completeCtx, catalogapp.CompleteTaskInput{
				TaskID:       task.ID,
				LeaseToken:   leaseToken,
				Succeeded:    false,
				ErrorCode:    "upstream_generation_failed",
				ErrorMessage: execErr.Error(),
			}, now.Add(time.Duration(latencyMS)*time.Millisecond))
			return true, completeErr
		}
		if res != nil {
			inTokens, outTokens, mediaSeconds := extractUsageMetrics(res)
			completeErr := store.CompleteTask(completeCtx, catalogapp.CompleteTaskInput{
				TaskID:     task.ID,
				LeaseToken: leaseToken,
				Succeeded:  true,
				Result:     res,
				Usage: catalog.UsageRecord{
					ID:           fmt.Sprintf("usg_%s_%d", task.ID, task.Attempt),
					ModelID:      modelID,
					LatencyMS:    latencyMS,
					InputTokens:  inTokens,
					OutputTokens: outTokens,
					MediaSeconds: mediaSeconds,
				},
			}, now.Add(time.Duration(latencyMS)*time.Millisecond))
			return true, completeErr
		}
	}

	return true, store.CompleteTask(context.WithoutCancel(ctx), catalogapp.CompleteTaskInput{
		TaskID: task.ID, LeaseToken: leaseToken, ErrorCode: "slot_not_implemented", ErrorMessage: "未配置任务执行器",
	}, now)
}

func invalidArtifact(slot string, result map[string]any) (string, string) {
	if result == nil {
		return "slot_not_implemented", "当前任务没有可用的执行器"
	}
	if result["mode"] == "loopback_contract" || result["mode"] == "worker_loop" {
		return "invalid_artifact", "模拟输出不能作为创作结果"
	}
	if isPromptEnhanceSlotCode(slot) {
		if s, _ := result["enhanced_prompt"].(string); strings.TrimSpace(s) != "" {
			return "", ""
		}
	} else if slot == "audio.asr_transcribe" {
		if segments, ok := result["segments"].([]audio.TranscriptSegment); ok && segments != nil {
			return "", ""
		}
	} else if slot == "workflow.execute" {
		if id, _ := result["workflow_run_id"].(string); strings.TrimSpace(id) != "" {
			return "", ""
		}
	} else {
		for _, k := range []string{"media_url", "output_url"} {
			u, _ := result[k].(string)
			for _, prefix := range []string{"/api/v1/media/", "https://", "http://", "data:image/"} {
				if strings.HasPrefix(u, prefix) && strings.TrimSpace(strings.TrimPrefix(u, prefix)) != "" {
					return "", ""
				}
			}
		}
	}
	return "empty_artifact", "任务没有返回有效产物"
}

func run(parent context.Context) (resultErr error) {
	component := "deployment_config"
	defer func() {
		if resultErr != nil {
			diagnostics.StartupFailure(component)
		}
	}()

	if err := deployconfig.Load(); err != nil {
		return err
	}

	component = "tracing"
	flushTraces, err := configureTracingFromEnv("worker")
	if err != nil {
		return err
	}
	defer func() {
		if flushTraces() != nil {
			slog.Warn("trace export incomplete")
		}
	}()

	component = "worker_config"
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL required")
	}
	concurrency, err := workerConcurrency(os.Getenv("WORKER_CONCURRENCY"))
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	component = "database"
	pool, err := postgres.OpenPool(ctx, dsn, int32(concurrency*2))
	if err != nil {
		return err
	}
	defer pool.Close()

	component = "worker_runtime"
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()

	queue := jobqueue.Queue{
		DB:    sqlDB,
		Slots: make(chan struct{}, concurrency),
	}
	if err := queue.Init(ctx); err != nil {
		return err
	}

	catalogRepo := postgres.NewCatalogRepo(pool)
	if bindings, err := catalogRepo.ListSlotBindings(ctx); err != nil {
		slog.Warn("cannot check async task bindings", "error", err)
	} else {
		var unsupported []string
		for _, binding := range bindings {
			if !catalogapp.HasAsyncExecutor(binding.SlotCode, binding.Modality) {
				unsupported = append(unsupported, binding.SlotCode)
			}
		}
		if len(unsupported) > 0 {
			slog.Info("slots without an async task executor", "slots", unsupported)
		}
	}

	var catCipher catalogapp.SecretCipher
	if kek, kekErr := envelope.LoadKEK(); kekErr == nil {
		keyID := os.Getenv("STUDIO_KEK_ID")
		if keyID == "" {
			keyID = "kek-v1"
		}
		if c, cErr := envelope.NewJSONCipher(keyID, kek); cErr == nil {
			catCipher = c
		}
		clear(kek)
	} else {
		slog.Warn("worker KEK unavailable; encrypted provider credentials cannot be decrypted", "error", kekErr)
	}
	catalogService := catalogapp.NewService(
		catalogRepo,
		catCipher,
		providers.NewProber(nil),
		compute.NewProber(nil),
		nil,
	)
	dataDir := strings.TrimSpace(os.Getenv("DATA_DIR"))
	if dataDir == "" {
		dataDir = "./data"
	}
	blobStore, blobBackend, blobErr := blob.OpenFromEnv(filepath.Join(dataDir, "blobs"))
	if blobErr != nil {
		return fmt.Errorf("worker blob store unavailable: %w", blobErr)
	} else {
		slog.Info("worker blob storage ready", "backend", blobBackend)
		if prober, ok := blobStore.(interface{ Probe(context.Context) error }); ok && blobBackend == "s3" {
			probeCtx, cancelProbe := context.WithTimeout(ctx, 5*time.Second)
			if probeErr := prober.Probe(probeCtx); probeErr != nil {
				slog.Warn("s3 bucket probe failed; verify BLOB_S3_ENDPOINT, BLOB_S3_BUCKET, and credentials", "backend", blobBackend, "reason", blob.ClassifyError(probeErr))
			}
			cancelProbe()
		}
	}

	imageTransport := http.DefaultTransport.(*http.Transport).Clone()
	imageTransport.ResponseHeaderTimeout = 8 * time.Minute
	imageTransport.IdleConnTimeout = 60 * time.Second
	imageTransport.TLSHandshakeTimeout = 30 * time.Second
	imageHTTPClient := &http.Client{
		Timeout:   10 * time.Minute,
		Transport: imageTransport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return netguard.ValidateOutboundEndpoint(req.URL.String())
		},
	}
	executor := buildLiveTaskExecutorWithAllDeps(
		catalogService,
		imageHTTPClient,
		blobStore,
		blobBackend,
		postgres.NewAudioRepo(pool),
		postgres.NewEditorRepo(pool),
		postgres.NewWorkflowRepo(pool),
	)

	component = "serve"
	slog.Info("durable worker ready with Phase 2 task claim & lease recovery loop", "concurrency", concurrency)

	var wg sync.WaitGroup
	for workerIdx := 0; workerIdx < concurrency; workerIdx++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			pollTicker := time.NewTicker(2 * time.Second)
			defer pollTicker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-pollTicker.C:
					claimCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
					worked, claimErr := processNextTaskWithExecutor(claimCtx, catalogRepo, executor, time.Now().UTC())
					cancel()
					if claimErr != nil {
						slog.Warn("worker task execution failed", "worker", idx, "error", claimErr)
					} else if worked {
						slog.Info("worker completed queued ai_task", "worker", idx)
					}
				}
			}
		}(workerIdx)
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		reclaimTicker := time.NewTicker(30 * time.Second)
		defer reclaimTicker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-reclaimTicker.C:
				reclaimCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				reclaimed, recErr := catalogRepo.ReclaimExpiredLeases(reclaimCtx, time.Now().UTC())
				cancel()
				if recErr != nil {
					slog.Warn("expired lease reclaim check failed", "error", recErr)
				} else if reclaimed > 0 {
					slog.Info("reclaimed expired phase 2 task leases", "count", reclaimed)
				}
			}
		}
	}()

	<-ctx.Done()
	wg.Wait()
	return nil
}

func workerConcurrency(raw string) (int, error) {
	if raw == "" {
		return 2, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 16 {
		return 0, errors.New("WORKER_CONCURRENCY must be an integer from 1 to 16")
	}
	return n, nil
}

func configureTracingFromEnv(service string) (func() error, error) {
	mode := os.Getenv("TRACE_MODE")
	if mode == "" || mode == "off" {
		return func() error { return nil }, nil
	}
	path := os.Getenv("TRACE_JSON_PATH")
	if mode != "json" || !filepath.IsAbs(path) {
		return nil, errors.New("explicit absolute JSON trace path required")
	}
	sink, err := tracing.NewJSONSink(path, 64<<20)
	if err != nil {
		return nil, err
	}
	tracer, err := tracing.New(sink, service, 256)
	if err != nil {
		_ = sink.Close()
		return nil, err
	}
	tracing.SetDefault(tracer)
	return func() error {
		tracing.SetDefault(nil)
		return sink.Close()
	}, nil
}

type slotExecutionResolver interface {
	ResolveTaskExecution(ctx context.Context, slotCode string, capabilityID *string) (*catalogapp.ResolvedSlotExecution, error)
}

func isPromptEnhanceSlotCode(slotCode string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(slotCode)), "prompt_enhance")
}

func isImageGenerationSlotCode(slotCode string) bool {
	if isPromptEnhanceSlotCode(slotCode) {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(slotCode))
	if strings.Contains(lower, "enhance") {
		return false
	}
	return strings.Contains(lower, "image")
}

func isVideoGenerationSlotCode(slotCode string) bool {
	lower := strings.ToLower(strings.TrimSpace(slotCode))
	return lower == "drama.shot_video" || strings.Contains(lower, "video")
}

func buildLiveTaskExecutor(resolver slotExecutionResolver, httpClient *http.Client) TaskExecutor {
	return buildLiveTaskExecutorWithStore(resolver, httpClient, nil, "")
}

func buildLiveTaskExecutorWithStore(
	resolver slotExecutionResolver,
	httpClient *http.Client,
	blobStore blob.Store,
	blobBackend string,
) TaskExecutor {
	return buildLiveTaskExecutorWithDeps(resolver, httpClient, blobStore, blobBackend, nil, nil)
}

func buildLiveTaskExecutorWithDeps(
	resolver slotExecutionResolver,
	httpClient *http.Client,
	blobStore blob.Store,
	blobBackend string,
	audioStore dubbingProjectStore,
	editorStore editorProjectStore,
) TaskExecutor {
	return buildLiveTaskExecutorWithAllDeps(resolver, httpClient, blobStore, blobBackend, audioStore, editorStore, nil)
}

func buildLiveTaskExecutorWithAllDeps(
	resolver slotExecutionResolver,
	httpClient *http.Client,
	blobStore blob.Store,
	blobBackend string,
	audioStore dubbingProjectStore,
	editorStore editorProjectStore,
	workflowStore workflowRunStore,
) TaskExecutor {
	return func(ctx context.Context, task *catalog.Task) (map[string]any, int, error) {
		if task == nil {
			return nil, 0, nil
		}
		extra := taskPayloadExtra(task.Payload)
		if task.SlotCode == "editor.render_mp4" {
			return executeEditorRenderMP4(ctx, httpClient, blobStore, blobBackend, editorStore, task, extra)
		}
		if task.SlotCode == "audio.sfx_generate" {
			return executeSoundFXGenerate(ctx, resolver, httpClient, blobStore, blobBackend, task, extra)
		}
		if task.SlotCode == "workflow.execute" {
			return executeWorkflowRun(ctx, resolver, httpClient, blobStore, workflowStore, editorStore, task, extra)
		}
		if resolver == nil {
			return nil, 0, nil
		}
		if task.SlotCode == "canvas.comfy_workflow" {
			return executeComfyUIWorkflowTask(ctx, resolver, httpClient, blobStore, blobBackend, task, extra)
		}
		if task.SlotCode == "audio.asr_transcribe" {
			started := time.Now()
			source, _ := extra["source_media_url"].(string)
			// If no GPU compute node is pinned and an OpenAI-compatible ASR slot is bound, use cloud /audio/transcriptions.
			if task.NodeID == nil {
				if execSlot, rErr := resolver.ResolveTaskExecution(ctx, task.SlotCode, task.CapabilityID); rErr == nil && execSlot != nil && execSlot.Provider.Protocol == catalog.ProtocolOpenAIChat {
					audioBytes, fname, readErr := readSpeechRawBytes(ctx, httpClient, blobStore, source)
					if readErr != nil {
						return nil, 1, readErr
					}
					lang, _ := extra["language"].(string)
					lowerASR := strings.ToLower(strings.TrimSpace(execSlot.Model.ModelCode))
					var segs []audio.TranscriptSegment
					var trErr error
					mode := "openai_asr_live"
					if (strings.HasPrefix(lowerASR, "qwen-audio-") && strings.Contains(lowerASR, "-asr")) || strings.HasPrefix(lowerASR, "qwen3-asr") {
						segs, trErr = providers.TranscribeDashScopeASR(ctx, httpClient, execSlot.Provider, execSlot.APIKey, execSlot.Model.ModelCode, audioBytes, fname, lang)
						mode = "dashscope_asr_live"
					} else {
						segs, trErr = providers.TranscribeOpenAIAudio(ctx, httpClient, execSlot.Provider, execSlot.APIKey, execSlot.Model.ModelCode, audioBytes, fname, lang)
					}
					if trErr != nil {
						return nil, int(time.Since(started).Milliseconds()), trErr
					}
					if err := audio.ValidateTranscriptSegments(segs); err != nil {
						return nil, 1, err
					}
					return map[string]any{"segments": segs, "mode": mode, "model_code": execSlot.Model.ModelCode}, int(time.Since(started).Milliseconds()), nil
				}
			}
			media, err := speechSource(ctx, httpClient, blobStore, source)
			if err != nil {
				return nil, 1, err
			}
			response, err := inferSpeech(ctx, resolver, httpClient, task, "funasr", map[string]any{
				"source_media_url": media, "language": extra["language"], "hotwords": extra["hotwords"], "diarization_enabled": extra["diarization_enabled"],
			})
			if err != nil {
				return nil, 1, err
			}
			if response.Segments == nil {
				return nil, 1, errors.New("识别服务未返回字幕字段")
			}
			if err := audio.ValidateTranscriptSegments(response.Segments); err != nil {
				return nil, 1, err
			}
			return map[string]any{"segments": response.Segments, "mode": response.Mode}, int(time.Since(started).Milliseconds()), nil
		}
		if isPromptEnhanceSlotCode(task.SlotCode) {
			execSlot, err := resolver.ResolveTaskExecution(ctx, task.SlotCode, task.CapabilityID)
			if err != nil {
				return nil, 1, fmt.Errorf("提示词增强任务无法解析模型配置: %w", err)
			}
			if execSlot == nil {
				return nil, 1, errors.New("提示词增强槽位未绑定可用模型")
			}
			if execSlot.Provider.HasCredential && strings.TrimSpace(execSlot.APIKey) == "" {
				return nil, 1, errors.New("供应商已配置加密密钥，但 Worker 未加载 STUDIO_KEK_BASE64，无法解密 API Key")
			}
			if strings.TrimSpace(execSlot.Provider.BaseURL) == "" {
				return nil, 1, errors.New("提示词增强模型供应商缺少有效的 Base URL")
			}
			req := extractImageRequestFromPayload(task.Payload)
			if strings.TrimSpace(req.Prompt) == "" {
				return nil, 1, errors.New("画面提示词不能为空")
			}
			started := time.Now()
			enhanced, enhUsage, enhErr := einort.EnhanceImagePromptWithUsage(ctx, httpClient, execSlot, req.Prompt)
			if enhErr != nil {
				if fbSlot := resolveFallbackSlot(ctx, resolver, task.SlotCode, execSlot.Capability.ID); fbSlot != nil {
					if fbEnh, fbUsage, fbErr := einort.EnhanceImagePromptWithUsage(ctx, httpClient, fbSlot, req.Prompt); fbErr == nil {
						enhanced, enhUsage, enhErr = fbEnh, fbUsage, nil
						execSlot = fbSlot
					}
				}
			}
			latencyMS := int(time.Since(started).Milliseconds())
			if latencyMS <= 0 {
				latencyMS = 1
			}
			if enhErr != nil {
				return nil, latencyMS, enhErr
			}
			resMap := map[string]any{
				"enhanced_prompt": enhanced,
				"prompt":          enhanced,
				"original_prompt": req.Prompt,
				"slot_code":       task.SlotCode,
				"model_code":      execSlot.Model.ModelCode,
				"mode":            "live_prompt_enhance",
				"latency_ms":      latencyMS,
			}
			if enhUsage != nil && (enhUsage.PromptTokens > 0 || enhUsage.CompletionTokens > 0 || enhUsage.TotalTokens > 0) {
				total := enhUsage.TotalTokens
				if total <= 0 {
					total = enhUsage.PromptTokens + enhUsage.CompletionTokens
				}
				resMap["usage"] = map[string]any{
					"input_tokens":  enhUsage.PromptTokens,
					"output_tokens": enhUsage.CompletionTokens,
					"total_tokens":  total,
				}
			}
			return resMap, latencyMS, nil
		}

		slotLooksLikeImage := isImageGenerationSlotCode(task.SlotCode)
		slotLooksLikeVideo := isVideoGenerationSlotCode(task.SlotCode)
		shotVoice := task.SlotCode == "audio.tts_clone"
		execSlot, err := resolver.ResolveTaskExecution(ctx, task.SlotCode, task.CapabilityID)
		if err != nil {
			if slotLooksLikeImage {
				return nil, 1, fmt.Errorf("图像任务无法解析模型配置: %w", err)
			}
			if slotLooksLikeVideo || shotVoice {
				return nil, 1, fmt.Errorf("媒体生成任务无法解析模型配置: %w", err)
			}
			return nil, 0, nil
		}
		if execSlot == nil {
			if slotLooksLikeVideo || shotVoice {
				return nil, 1, errors.New("生成槽位未绑定可用模型，无法生成媒体产物")
			}
			return nil, 0, nil
		}
		mod := execSlot.Capability.Modality
		isVideoTask := mod == catalog.ModalityVideoGeneration || slotLooksLikeVideo
		if isVideoTask {
			if !providers.IsSupportedVideoExecution(execSlot.Provider, execSlot.Model.ModelCode) {
				return nil, 1, errors.New("当前 Worker 尚未接入该视频模型，请绑定 Wan 2.2/2.5/2.6/2.7/3.0 / HappyWan / HappyHorse / 可灵 / MiniMax / 火山方舟 / ComfyUI 视频模型")
			}
		}
		var isImageTask bool
		switch mod {
		case catalog.ModalityImageGeneration, catalog.ModalityImageInpaint, catalog.ModalityImageCutout:
			isImageTask = true
		case "":
			isImageTask = slotLooksLikeImage
		default:
			isImageTask = false
		}
		if !isImageTask && !isVideoTask && !shotVoice {
			return nil, 0, nil
		}
		if execSlot.Provider.HasCredential && strings.TrimSpace(execSlot.APIKey) == "" {
			return nil, 1, errors.New("供应商已配置加密密钥，但 Worker 未加载 STUDIO_KEK_BASE64，无法解密 API Key")
		}
		if strings.TrimSpace(execSlot.Provider.BaseURL) == "" {
			return nil, 1, errors.New("图像模型供应商缺少有效的 Base URL")
		}

		req := extractImageRequestFromPayload(task.Payload)
		if mod == catalog.ModalityImageCutout && strings.TrimSpace(req.Prompt) == "" {
			req.Prompt = "remove background, isolate main subject cleanly"
		}
		if strings.TrimSpace(req.Prompt) == "" {
			return nil, 1, errors.New("图像生成提示词不能为空")
		}

		started := time.Now()
		for i, ref := range req.ReferenceURLs {
			media, err := modelImageInput(ctx, blobStore, ref)
			if err != nil {
				return nil, 1, err
			}
			req.ReferenceURLs[i] = media
		}
		if isVideoTask || shotVoice {
			if blobStore == nil {
				return nil, 1, errors.New("保存漫剧素材需要对象存储")
			}
			kind := "video"
			var mediaRes *providers.MediaGenResult
			var err error
			if shotVoice {
				kind = "audio"
				voice, _ := extra["voice_id"].(string)
				if voice == "" {
					voice = "Cherry"
				}
				if strings.HasPrefix(voice, "voc_") {
					if audioStore == nil {
						return nil, 1, errors.New("音色库不可用")
					}
					profile, e := audioStore.GetVoice(ctx, voice)
					if e != nil {
						return nil, 1, e
					}
					if profile == nil {
						return nil, 1, errors.New("找不到所选音色")
					}
					ref, e := speechSource(ctx, httpClient, blobStore, profile.ReferenceAudioURL)
					if e != nil {
						return nil, 1, e
					}
					out, e := inferSpeech(ctx, resolver, httpClient, task, profile.Engine, map[string]any{
						"text": req.Prompt, "voice_id": voice, "reference_audio_url": ref, "reference_duration_sec": profile.ReferenceDurationSec,
						"reference_transcript": profile.ReferenceTranscript, "speed": extra["speed"], "emotion": extra["emotion"], "pause_ms": extra["pause_ms"],
					})
					if e != nil {
						return nil, 1, e
					}
					if out.AudioBase64 == "" || !strings.HasPrefix(out.Mime, "audio/") {
						return nil, 1, errors.New("克隆音色未生成音频")
					}
					mediaRes = &providers.MediaGenResult{MediaURL: "data:" + out.Mime + ";base64," + out.AudioBase64}
				} else {
					speedVal := toFloatValue(extra["speed"])
					if speedVal <= 0 {
						speedVal = 1.0
					}
					lowerTTS := strings.ToLower(strings.TrimSpace(execSlot.Model.ModelCode))
					if strings.HasPrefix(lowerTTS, "qwen-audio-") || strings.HasPrefix(lowerTTS, "qwen3-tts-") || strings.HasPrefix(lowerTTS, "qwen-tts") || strings.HasPrefix(lowerTTS, "cosyvoice") {
						mediaRes, err = providers.GenerateShotVoiceWithOptions(ctx, httpClient, execSlot.Provider, execSlot.APIKey, execSlot.Model.ModelCode, req.Prompt, voice, speedVal)
					} else {
						mediaRes, err = providers.GenerateOpenAISpeech(ctx, httpClient, execSlot.Provider, execSlot.APIKey, execSlot.Model.ModelCode, req.Prompt, voice, speedVal)
					}
				}
			} else {
				params, _ := task.Payload["params"].(map[string]any)
				if params == nil {
					params = task.Payload
				}
				seconds, _ := params["duration_seconds"].(float64)
				firstFrame, _ := extra["first_frame"].(bool)
				lastFrameURL, _ := extra["last_frame_url"].(string)
				if strings.TrimSpace(lastFrameURL) != "" {
					if resolvedLast, lErr := modelImageInput(ctx, blobStore, lastFrameURL); lErr == nil {
						lastFrameURL = resolvedLast
					}
				}
				drivingAudioURL, _ := extra["driving_audio_url"].(string)
				if strings.TrimSpace(drivingAudioURL) != "" {
					if resolvedAudio, aErr := speechSource(ctx, httpClient, blobStore, drivingAudioURL); aErr == nil {
						drivingAudioURL = resolvedAudio
					} else {
						drivingAudioURL = ""
					}
				}
				generateAudio, _ := extra["generate_audio"].(bool)
				resolutionStr, _ := params["resolution"].(string)
				if strings.TrimSpace(resolutionStr) == "" {
					resolutionStr, _ = extra["resolution"].(string)
				}
				shotTypeStr, _ := extra["shot_type"].(string)
				vOpts := providers.VideoGenOptions{
					DurationSeconds:   int(seconds),
					FirstFrame:        firstFrame,
					LastFrameURL:      lastFrameURL,
					ReferenceBindings: req.ReferenceBindings,
					DrivingAudioURL:   drivingAudioURL,
					GenerateAudio:     generateAudio,
					Resolution:        strings.TrimSpace(resolutionStr),
					ShotType:          strings.TrimSpace(shotTypeStr),
					PromptExtend:      req.PromptExtend,
				}
				mediaRes, err = providers.GenerateProviderVideo(ctx, httpClient, execSlot.Provider, execSlot.APIKey, execSlot.Model.ModelCode, req, vOpts)
				if err != nil {
					if fbSlot := resolveFallbackSlot(ctx, resolver, task.SlotCode, execSlot.Capability.ID); fbSlot != nil {
						if fbRes, fbErr := providers.GenerateProviderVideo(ctx, httpClient, fbSlot.Provider, fbSlot.APIKey, fbSlot.Model.ModelCode, req, vOpts); fbErr == nil {
							mediaRes = fbRes
							execSlot = fbSlot
							err = nil
							extra["fallback_used"] = true
						}
					}
				}
			}
			if err != nil {
				return nil, int(time.Since(started).Milliseconds()), err
			}
			media, err := persistGeneratedMedia(ctx, httpClient, blobStore, task.WorkspaceID, task.ID, mediaRes.MediaURL, kind)
			if err != nil {
				return nil, int(time.Since(started).Milliseconds()), err
			}
			storedURL := "/api/v1/media/" + media.Key
			latencyMS := int(time.Since(started).Milliseconds())
			if latencyMS <= 0 {
				latencyMS = 1
			}
			outMap := map[string]any{
				"media_url":       storedURL,
				"output_url":      storedURL,
				"model_code":      execSlot.Model.ModelCode,
				"storage_key":     media.Key,
				"storage_backend": blobBackend,
				"latency_ms":      latencyMS,
			}
			if usageMap := mediaRes.Usage.ToResultMap(); usageMap != nil {
				outMap["usage"] = usageMap
			}
			if fb, _ := extra["fallback_used"].(bool); fb {
				outMap["fallback_used"] = true
			}
			if shotVoice {
				if rc, gErr := blobStore.GetStream(ctx, media.Key); gErr == nil {
					if audioBytes, rErr := io.ReadAll(io.LimitReader(rc, 64<<20)); rErr == nil {
						if durMS := probeAudioDurationMS(ctx, audioBytes, path.Ext(media.Key)); durMS > 0 {
							outMap["duration_ms"] = durMS
						}
					}
					_ = rc.Close()
				}
			} else if isVideoTask {
				if lf := extractAndPersistVideoLastFrame(ctx, blobStore, task.WorkspaceID, task.ID, media.Key); lf != "" {
					outMap["last_frame_url"] = lf
				}
			}
			return outMap, latencyMS, nil
		}
		var res *providers.ImageGenResult
		var genErr error
		fallbackUsed := false
		model := execSlot.Model.ModelCode
		runImageCall := func(slot *catalogapp.ResolvedSlotExecution) (*providers.ImageGenResult, error) {
			m := slot.Model.ModelCode
			if slot.Provider.Protocol == catalog.ProtocolComfyUIHTTP {
				wf, _ := extra["workflow_json"].(map[string]any)
				return providers.ExecuteComfyUIWorkflow(ctx, httpClient, slot.Provider, slot.APIKey, wf, providers.ComfyUIParams{
					Prompt:         req.Prompt,
					NegativePrompt: req.NegativePrompt,
					Seed:           req.Seed,
					ReferenceURLs:  req.ReferenceURLs,
					Extra:          extra,
				})
			}
			if mod == catalog.ModalityImageInpaint || task.SlotCode == "canvas.image_inpaint" {
				reqCopy := req
				reqCopy.MaskData, _ = extra["mask_data"].(string)
				if strings.ToLower(strings.TrimSpace(m)) == "wanx2.1-imageedit" || strings.HasPrefix(strings.ToLower(m), "qwen-image") || strings.HasPrefix(strings.ToLower(m), "wan2.7-image") {
					return providers.GenerateMaskedImage(ctx, httpClient, slot.Provider, slot.APIKey, m, reqCopy)
				}
				return providers.GenerateImage(ctx, httpClient, slot.Provider, slot.APIKey, m, reqCopy)
			}
			if mod == catalog.ModalityImageCutout && strings.HasPrefix(m, "qwen-image") {
				reqCopy := req
				if sourceRatio, _ := extra["source_aspect_ratio"].(string); sourceRatio != "" {
					reqCopy.AspectRatio = sourceRatio
				}
				return generateQwenCutout(ctx, httpClient, slot.Provider, slot.APIKey, m, reqCopy)
			}
			return providers.GenerateImage(ctx, httpClient, slot.Provider, slot.APIKey, m, req)
		}
		_ = model
		res, genErr = runImageCall(execSlot)
		if genErr != nil {
			if fbSlot := resolveFallbackSlot(ctx, resolver, task.SlotCode, execSlot.Capability.ID); fbSlot != nil {
				if fbRes, fbErr := runImageCall(fbSlot); fbErr == nil {
					res = fbRes
					execSlot = fbSlot
					genErr = nil
					fallbackUsed = true
				}
			}
		}
		latencyMS := int(time.Since(started).Milliseconds())
		if latencyMS <= 0 {
			latencyMS = 1
		}
		if genErr != nil {
			return nil, latencyMS, genErr
		}

		result := map[string]any{
			"media_url":  res.MediaURL,
			"output_url": res.MediaURL,
			"slot_code":  task.SlotCode,
			"model_code": execSlot.Model.ModelCode,
			"mode":       res.Mode,
			"latency_ms": latencyMS,
		}
		if fallbackUsed {
			result["fallback_used"] = true
		}
		if usageMap := res.Usage.ToResultMap(); usageMap != nil {
			result["usage"] = usageMap
		}
		if blobStore != nil {
			persisted, persistErr := persistGeneratedImage(ctx, httpClient, blobStore, task.WorkspaceID, task.ID, res.MediaURL)
			if persistErr != nil {
				slog.Warn("failed to persist generated image to blob store", "task_id", task.ID, "backend", blobBackend, "error", persistErr)
				return nil, latencyMS, fmt.Errorf("持久化生成图像到对象存储失败: %w", persistErr)
			}
			storedURL := "/api/v1/media/" + persisted.Key
			result["media_url"] = storedURL
			result["output_url"] = storedURL
			result["storage_backend"] = blobBackend
			result["storage_key"] = persisted.Key
			result["content_type"] = persisted.ContentType
			result["size_bytes"] = persisted.SizeBytes
			if !strings.HasPrefix(res.MediaURL, "data:") {
				result["upstream_url"] = res.MediaURL
			}
		}
		return result, latencyMS, nil
	}
}

func toIntValue(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	case float32:
		return int(n)
	default:
		return 0
	}
}

func toFloatValue(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return 0
	}
}

func extractUsageMetrics(res map[string]any) (inputTokens, outputTokens int, mediaSeconds float64) {
	if len(res) == 0 {
		return 0, 0, 0
	}
	rawUsage, ok := res["usage"]
	if !ok || rawUsage == nil {
		return 0, 0, 0
	}
	switch u := rawUsage.(type) {
	case *providers.UpstreamUsage:
		if u != nil {
			return u.InputTokens, u.OutputTokens, u.DurationSeconds
		}
	case providers.UpstreamUsage:
		return u.InputTokens, u.OutputTokens, u.DurationSeconds
	case map[string]any:
		inTok := toIntValue(u["input_tokens"])
		if inTok <= 0 {
			inTok = toIntValue(u["prompt_tokens"])
		}
		outTok := toIntValue(u["output_tokens"])
		if outTok <= 0 {
			outTok = toIntValue(u["completion_tokens"])
		}
		dur := toFloatValue(u["duration_seconds"])
		if dur <= 0 {
			dur = toFloatValue(u["video_duration"])
		}
		if dur <= 0 {
			dur = toFloatValue(u["duration"])
		}
		return max(0, inTok), max(0, outTok), max(0, dur)
	}
	return 0, 0, 0
}

const maxDownloadImageBytes = 32 << 20

func safePathSegment(raw string, fallback string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return fallback
	}
	return b.String()
}

func extForImageContentType(ct string) string {
	lower := strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	switch lower {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	default:
		return ".png"
	}
}

func persistGeneratedImage(
	ctx context.Context,
	httpClient *http.Client,
	store blob.Store,
	workspaceID, taskID, mediaURL string,
) (blob.ObjectInfo, error) {
	if store == nil {
		return blob.ObjectInfo{}, errors.New("blob store is nil")
	}
	if strings.HasPrefix(mediaURL, "data:") {
		return persistGeneratedImageOnce(ctx, httpClient, store, workspaceID, taskID, mediaURL)
	}
	var lastErr error
	backoffs := []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond}
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(backoffs[attempt-1])
			select {
			case <-ctx.Done():
				timer.Stop()
				return blob.ObjectInfo{}, ctx.Err()
			case <-timer.C:
			}
		}
		info, err := persistGeneratedImageOnce(ctx, httpClient, store, workspaceID, taskID, mediaURL)
		if err == nil {
			return info, nil
		}
		lastErr = err
	}
	return blob.ObjectInfo{}, lastErr
}

func persistGeneratedImageOnce(
	ctx context.Context,
	httpClient *http.Client,
	store blob.Store,
	workspaceID, taskID, mediaURL string,
) (blob.ObjectInfo, error) {
	var imgBytes []byte

	if strings.HasPrefix(mediaURL, "data:") {
		comma := strings.IndexByte(mediaURL, ',')
		if comma < 0 {
			return blob.ObjectInfo{}, errors.New("invalid data URI")
		}
		meta := mediaURL[5:comma]
		payload := mediaURL[comma+1:]
		if !strings.Contains(strings.ToLower(meta), ";base64") {
			return blob.ObjectInfo{}, errors.New("unsupported non-base64 data URI")
		}
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return blob.ObjectInfo{}, fmt.Errorf("decode image data URI: %w", err)
		}
		imgBytes = decoded
	} else {
		if err := netguard.ValidateOutboundEndpoint(mediaURL); err != nil {
			return blob.ObjectInfo{}, fmt.Errorf("invalid generated media URL: %w", err)
		}
		if httpClient == nil {
			httpClient = &http.Client{Timeout: 10 * time.Minute}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, mediaURL, nil)
		if err != nil {
			return blob.ObjectInfo{}, err
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			return blob.ObjectInfo{}, fmt.Errorf("download generated image: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return blob.ObjectInfo{}, fmt.Errorf("download generated image status %d", resp.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadImageBytes+1))
		if err != nil {
			return blob.ObjectInfo{}, fmt.Errorf("read generated image body: %w", err)
		}
		if int64(len(body)) > maxDownloadImageBytes {
			return blob.ObjectInfo{}, errors.New("generated image exceeds 32 MiB limit")
		}
		imgBytes = body
	}

	if len(imgBytes) == 0 {
		return blob.ObjectInfo{}, errors.New("downloaded image is empty")
	}
	contentType := http.DetectContentType(imgBytes)
	if !strings.HasPrefix(contentType, "image/") {
		return blob.ObjectInfo{}, errors.New("图像服务未返回有效的图片内容")
	}
	ext := extForImageContentType(contentType)
	key := fmt.Sprintf(
		"outputs/%s/%s%s",
		safePathSegment(workspaceID, "ws_default"),
		safePathSegment(taskID, "task"),
		ext,
	)
	return store.PutStream(ctx, key, bytes.NewReader(imgBytes), contentType)
}

func taskPayloadExtra(payload map[string]any) map[string]any {
	if params, ok := payload["params"].(map[string]any); ok {
		extra, _ := params["extra"].(map[string]any)
		return extra
	}
	extra, _ := payload["extra"].(map[string]any)
	return extra
}

func extractImageRequestFromPayload(payload map[string]any) providers.ImageGenRequest {
	req := providers.ImageGenRequest{}
	if payload == nil {
		return req
	}
	src := payload
	if p, ok := payload["prompt"].(string); !ok || strings.TrimSpace(p) == "" {
		if nested, ok := payload["params"].(map[string]any); ok && nested != nil {
			src = nested
		}
	}
	if p, ok := src["prompt"].(string); ok {
		req.Prompt = strings.TrimSpace(p)
	}
	if ar, ok := src["aspect_ratio"].(string); ok {
		req.AspectRatio = strings.TrimSpace(ar)
	}
	if res, ok := src["resolution"].(string); ok {
		req.Resolution = strings.TrimSpace(res)
	}
	if extra, ok := src["extra"].(map[string]any); ok && extra != nil {
		if neg, ok := extra["negative_prompt"].(string); ok {
			req.NegativePrompt = strings.TrimSpace(neg)
		}
		switch s := extra["seed"].(type) {
		case float64:
			v := int64(s)
			req.Seed = &v
		case int64:
			v := s
			req.Seed = &v
		case int:
			v := int64(s)
			req.Seed = &v
		}
		if pe, ok := extra["prompt_extend"].(bool); ok {
			req.PromptExtend = &pe
		}
		if rawBindings, ok := extra["reference_bindings"].([]any); ok {
			for _, item := range rawBindings {
				if m, ok := item.(map[string]any); ok {
					u, _ := m["url"].(string)
					if strings.TrimSpace(u) == "" {
						continue
					}
					role, _ := m["role"].(string)
					name, _ := m["name"].(string)
					req.ReferenceBindings = append(req.ReferenceBindings, providers.ReferenceBinding{
						Role: strings.TrimSpace(role),
						Name: strings.TrimSpace(name),
						URL:  strings.TrimSpace(u),
					})
				}
			}
		}
		if refs, ok := extra["reference_urls"].([]any); ok {
			for _, item := range refs {
				if u, ok := item.(string); ok && strings.TrimSpace(u) != "" {
					req.ReferenceURLs = append(req.ReferenceURLs, strings.TrimSpace(u))
				}
			}
		}
		if len(req.ReferenceURLs) == 0 {
			if srcURL, ok := extra["source_image_url"].(string); ok && strings.TrimSpace(srcURL) != "" {
				req.ReferenceURLs = append(req.ReferenceURLs, strings.TrimSpace(srcURL))
			}
		}
	}
	return req
}
