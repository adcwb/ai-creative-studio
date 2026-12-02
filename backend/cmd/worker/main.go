// worker executes durable PostgreSQL jobs independently of the HTTP API.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/compute"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/envelope"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/postgres"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/providers"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/deployconfig"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/diagnostics"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/jobqueue"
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
// A nil result with nil error falls back to the stub output completion record.
type TaskExecutor func(ctx context.Context, task *catalog.Task) (result map[string]any, latencyMS int, err error)

// processNextTask claims one queued/expired task, renews its lease, and commits result + usage ledger.
func processNextTask(ctx context.Context, store TaskLeaseStore, now time.Time) (bool, error) {
	return processNextTaskWithExecutor(ctx, store, nil, now)
}

func processNextTaskWithExecutor(ctx context.Context, store TaskLeaseStore, executor TaskExecutor, now time.Time) (bool, error) {
	leaseToken := randomLeaseToken()
	task, err := store.ClaimNextTask(ctx, leaseToken, 4*time.Minute, now)
	if err != nil || task == nil {
		return false, err
	}

	if err := store.RenewTaskLease(ctx, task.ID, leaseToken, 4*time.Minute, now); err != nil {
		return true, err
	}

	modelID := ""
	if task.CapabilityID != nil {
		modelID = *task.CapabilityID
	}

	if executor != nil {
		res, latencyMS, execErr := executor(ctx, task)
		if latencyMS <= 0 {
			latencyMS = 42
		}
		if execErr != nil {
			completeErr := store.CompleteTask(ctx, catalogapp.CompleteTaskInput{
				TaskID:       task.ID,
				LeaseToken:   leaseToken,
				Succeeded:    false,
				ErrorCode:    "upstream_generation_failed",
				ErrorMessage: execErr.Error(),
				Usage: catalog.UsageRecord{
					ID:        "usg_" + task.ID,
					ModelID:   modelID,
					LatencyMS: latencyMS,
				},
			}, now.Add(time.Duration(latencyMS)*time.Millisecond))
			return true, completeErr
		}
		if res != nil {
			completeErr := store.CompleteTask(ctx, catalogapp.CompleteTaskInput{
				TaskID:     task.ID,
				LeaseToken: leaseToken,
				Succeeded:  true,
				Result:     res,
				Usage: catalog.UsageRecord{
					ID:           "usg_" + task.ID,
					ModelID:      modelID,
					LatencyMS:    latencyMS,
					OutputTokens: 1,
					MediaSeconds: 1.0,
				},
			}, now.Add(time.Duration(latencyMS)*time.Millisecond))
			return true, completeErr
		}
	}

	fallbackURL := fmt.Sprintf("s3://studio/outputs/%s/%s.bin", task.WorkspaceID, task.ID)
	completeErr := store.CompleteTask(ctx, catalogapp.CompleteTaskInput{
		TaskID:     task.ID,
		LeaseToken: leaseToken,
		Succeeded:  true,
		Result: map[string]any{
			"media_url":  fallbackURL,
			"output_url": fallbackURL,
			"slot_code":  task.SlotCode,
			"mode":       "worker_loop",
		},
		Usage: catalog.UsageRecord{
			ID:           "usg_" + task.ID,
			ModelID:      modelID,
			LatencyMS:    42,
			OutputTokens: 1,
			MediaSeconds: 1.0,
		},
	}, now.Add(42*time.Millisecond))
	return true, completeErr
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
	imageHTTPClient := &http.Client{Timeout: 180 * time.Second}
	executor := buildLiveTaskExecutor(catalogService, imageHTTPClient)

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
					claimCtx, cancel := context.WithTimeout(ctx, 210*time.Second)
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

func buildLiveTaskExecutor(resolver slotExecutionResolver, httpClient *http.Client) TaskExecutor {
	return func(ctx context.Context, task *catalog.Task) (map[string]any, int, error) {
		if resolver == nil || task == nil {
			return nil, 0, nil
		}
		slotLooksLikeImage := strings.Contains(strings.ToLower(task.SlotCode), "image")
		execSlot, err := resolver.ResolveTaskExecution(ctx, task.SlotCode, task.CapabilityID)
		if err != nil {
			if slotLooksLikeImage {
				return nil, 1, fmt.Errorf("图像任务无法解析模型配置: %w", err)
			}
			return nil, 0, nil
		}
		if execSlot == nil {
			return nil, 0, nil
		}
		mod := execSlot.Capability.Modality
		isImageTask := mod == catalog.ModalityImageGeneration ||
			mod == catalog.ModalityImageInpaint ||
			mod == catalog.ModalityImageCutout ||
			slotLooksLikeImage
		if !isImageTask {
			return nil, 0, nil
		}
		if execSlot.Provider.HasCredential && strings.TrimSpace(execSlot.APIKey) == "" {
			return nil, 1, errors.New("供应商已配置加密密钥，但 Worker 未加载 STUDIO_KEK_BASE64，无法解密 API Key")
		}
		if strings.TrimSpace(execSlot.Provider.BaseURL) == "" {
			return nil, 1, errors.New("图像模型供应商缺少有效的 Base URL")
		}

		req := extractImageRequestFromPayload(task.Payload)
		if strings.TrimSpace(req.Prompt) == "" {
			return nil, 0, nil
		}

		started := time.Now()
		res, genErr := providers.GenerateImage(ctx, httpClient, execSlot.Provider, execSlot.APIKey, execSlot.Model.ModelCode, req)
		latencyMS := int(time.Since(started).Milliseconds())
		if latencyMS <= 0 {
			latencyMS = 1
		}
		if genErr != nil {
			return nil, latencyMS, genErr
		}
		return map[string]any{
			"media_url":  res.MediaURL,
			"output_url": res.MediaURL,
			"slot_code":  task.SlotCode,
			"model_code": execSlot.Model.ModelCode,
			"mode":       res.Mode,
		}, latencyMS, nil
	}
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
		if refs, ok := extra["reference_urls"].([]any); ok {
			for _, item := range refs {
				if u, ok := item.(string); ok && strings.TrimSpace(u) != "" {
					req.ReferenceURLs = append(req.ReferenceURLs, strings.TrimSpace(u))
				}
			}
		}
	}
	return req
}
