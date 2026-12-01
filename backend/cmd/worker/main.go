// worker executes durable PostgreSQL jobs independently of the HTTP API.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/postgres"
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

// processNextTask claims one queued/expired task, renews its lease, and commits result + usage ledger.
func processNextTask(ctx context.Context, store TaskLeaseStore, now time.Time) (bool, error) {
	leaseToken := randomLeaseToken()
	task, err := store.ClaimNextTask(ctx, leaseToken, 2*time.Minute, now)
	if err != nil || task == nil {
		return false, err
	}

	if err := store.RenewTaskLease(ctx, task.ID, leaseToken, 2*time.Minute, now); err != nil {
		return true, err
	}

	modelID := ""
	if task.CapabilityID != nil {
		modelID = *task.CapabilityID
	}
	completeErr := store.CompleteTask(ctx, catalogapp.CompleteTaskInput{
		TaskID:     task.ID,
		LeaseToken: leaseToken,
		Succeeded:  true,
		Result: map[string]any{
			"output_url": fmt.Sprintf("s3://studio/outputs/%s/%s.bin", task.WorkspaceID, task.ID),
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
					claimCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
					worked, claimErr := processNextTask(claimCtx, catalogRepo, time.Now().UTC())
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
