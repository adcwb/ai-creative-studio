package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/assetapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/audioapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/avatarapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/canvasapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/dramaapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/editorapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/healthapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/drama"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/compute"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/crypto"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/einort"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/envelope"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/mcpgw"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/mediaengine/jianying"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/postgres"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/providers"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/deployconfig"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/diagnostics"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/servicehost"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/tracing"
	"github.com/adcwb/ai-creative-studio/backend/internal/transport/httpapi"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	diagnostics.Configure("api")
	if err := diagnostics.Invoke(context.Background(), "startup_error", func() error {
		return servicehost.Run("CreativeStudioAPI", run)
	}); err != nil {
		os.Exit(1)
	}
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
	configStore, err := deployconfig.Open()
	if err != nil {
		return err
	}

	component = "tracing"
	flushTraces, err := configureTracingFromEnv("api")
	if err != nil {
		return err
	}
	defer func() {
		if flushTraces() != nil {
			slog.Warn("trace export incomplete")
		}
	}()

	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	var pinger healthapp.DBPinger
	var iamService *iamapp.Service
	var catalogService *catalogapp.Service
	var agentService *agentapp.Service
	var canvasService *canvasapp.Service
	var audioService *audioapp.Service
	var dramaService *dramaapp.Service
	var editorService *editorapp.Service
	var avatarService *avatarapp.Service
	var assetService *assetapp.Service
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		component = "database"
		maxConns, err := pgMaxConns(os.Getenv("PG_MAX_CONNS"))
		if err != nil {
			return err
		}
		pool, err := postgres.OpenPool(ctx, dsn, maxConns)
		if err != nil {
			return err
		}
		defer pool.Close()
		pinger = postgres.PoolPinger{Pool: pool}

		iamCfg := iamapp.Config{
			SessionTTL:                  httpapi.SessionCookieTTL,
			AllowedEmailDomainsOverride: splitNonEmpty(os.Getenv("AUTH_ALLOWED_EMAIL_DOMAINS")),
		}
		switch strings.TrimSpace(os.Getenv("AUTH_ALLOW_REGISTRATION")) {
		case "true":
			v := true
			iamCfg.RegistrationEnabledOverride = &v
		case "false":
			v := false
			iamCfg.RegistrationEnabledOverride = &v
		}
		iamRepo := postgres.NewIAMRepo(pool)
		iamService = iamapp.NewService(
			iamRepo,
			crypto.NewArgon2Hasher(),
			cryptoTokenGenerator{},
			httpapi.HashSessionToken,
			iamCfg,
		)

		var catCipher catalogapp.SecretCipher
		var agCipher agentapp.SecretCipher
		if kek, kekErr := envelope.LoadKEK(); kekErr == nil {
			keyID := env("STUDIO_KEK_ID", "kek-v1")
			if c, cErr := envelope.NewJSONCipher(keyID, kek); cErr == nil {
				catCipher = c
				agCipher = c
			}
			clear(kek)
		}
		catalogService = catalogapp.NewService(
			postgres.NewCatalogRepo(pool),
			catCipher,
			providers.NewProber(nil),
			compute.NewProber(nil),
			cryptoTokenGenerator{},
		)
		catalogService.SetAuditWriter(iamRepo)
		mcpClient := mcpgw.NewClient(nil)
		einoRuntime := einort.NewRuntime(catalogService, mcpClient, postgres.NewAgentCheckPointStore(pool))
		agentService = agentapp.NewService(
			postgres.NewAgentRepo(pool),
			agCipher,
			mcpClient,
			einoRuntime,
			cryptoTokenGenerator{},
		)
		agentService.SetAuditWriter(iamRepo)

		canvasService = canvasapp.NewService(postgres.NewCanvasRepo(pool), catalogTaskBridge{svc: catalogService}, cryptoTokenGenerator{})
		audioService = audioapp.NewService(postgres.NewAudioRepo(pool), audioTaskBridge{svc: catalogService}, cryptoTokenGenerator{})
		editorService = editorapp.NewService(postgres.NewEditorRepo(pool), jianying.NewBuilder(), editorRenderBridge{svc: catalogService}, cryptoTokenGenerator{})
		dramaService = dramaapp.NewService(postgres.NewDramaRepo(pool), dramaTaskBridge{svc: catalogService}, dramaEditorBridge{svc: editorService}, cryptoTokenGenerator{})
		dramaService.SetScriptGenerator(einort.NewDramaScriptGenerator(catalogService, nil))
		avatarService = avatarapp.NewService(postgres.NewAvatarRepo(pool), avatarTaskBridge{svc: catalogService}, cryptoTokenGenerator{})
		assetService = assetapp.NewService(postgres.NewAssetRepo(pool), cryptoTokenGenerator{})
	}

	component = "http"
	blobStore, blobBackend, blobErr := blob.OpenFromEnv(filepath.Join(env("DATA_DIR", "./data"), "blobs"))
	if blobErr != nil {
		slog.Warn("server blob store unavailable; /api/v1/media disabled", "error", blobErr)
	} else {
		slog.Info("server blob storage ready", "backend", blobBackend)
	}
	trustedOrigins, originErr := deployconfig.TrustedOrigins(
		env("FRONTEND_ORIGIN", "http://localhost:5173"),
		strings.Split(os.Getenv("AUTH_ALLOWED_ORIGINS"), ","),
	)

	router := httpapi.NewRouter(httpapi.RouterConfig{
		HealthService:     healthapp.NewService(httpapi.BuildRevision, pinger),
		IAMService:        iamService,
		CatalogService:    catalogService,
		AgentService:      agentService,
		CanvasService:     canvasService,
		AudioService:      audioService,
		DramaService:      dramaService,
		EditorService:     editorService,
		AvatarService:     avatarService,
		AssetService:      assetService,
		MediaStore:        blobStore,
		ConfigStore:       configStore,
		TrustedOrigins:    trustedOrigins,
		OriginErr:         originErr,
		SecureCookie:      os.Getenv("AUTH_COOKIE_SECURE") != "false",
		TrustedProxyCIDRs: splitNonEmpty(os.Getenv("AUTH_TRUSTED_PROXY_CIDRS")),
	})

	srv := &http.Server{
		Addr:              env("HTTP_ADDR", "127.0.0.1:8080"),
		Handler:           router,
		ErrorLog:          diagnostics.ServerErrorLogger(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      300 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	component = "metrics"
	metricsMux := http.NewServeMux()
	metricsMux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		stats := tracing.DefaultStats()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = w.Write([]byte(
			"studio_trace_exported_total " + strconv.FormatUint(stats.Exported, 10) + "\n" +
				"studio_trace_dropped_total " + strconv.FormatUint(stats.Dropped, 10) + "\n" +
				"studio_trace_failures_total " + strconv.FormatUint(stats.Failures, 10) + "\n",
		))
	})
	metrics, listener, err := metricsServer(os.Getenv("METRICS_ADDR"), metricsMux)
	if err != nil {
		return err
	}
	if metrics != nil {
		defer metrics.Close()
	}

	component = "serve"
	errs := make(chan error, 2)
	if metrics != nil {
		go func() { errs <- metrics.Serve(listener) }()
	}
	go func() {
		slog.Info("studio API listening", "address", srv.Addr, "revision", httpapi.BuildRevision)
		errs <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
	case err = <-errs:
	}
	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	shutdownErr := srv.Shutdown(shutdownCtx)
	if metrics != nil {
		_ = metrics.Shutdown(shutdownCtx)
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return shutdownErr
}

func pgMaxConns(raw string) (int32, error) {
	if raw == "" {
		return 16, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 256 {
		return 0, errors.New("PG_MAX_CONNS must be an integer from 1 to 256")
	}
	return int32(n), nil
}

type cryptoTokenGenerator struct{}

func (cryptoTokenGenerator) NewToken() (string, error) {
	return crypto.RandomToken(32)
}

type catalogTaskBridge struct {
	svc *catalogapp.Service
}

func (b catalogTaskBridge) DispatchTask(ctx context.Context, actor iam.SubjectContext, req canvasapp.TaskDispatchRequest) (string, error) {
	t, _, err := b.svc.SubmitTask(ctx, actor, catalogapp.SubmitTaskInput{
		IdempotencyKey: req.IdempotencyKey,
		WorkspaceID:    req.WorkspaceID,
		SlotCode:       req.SlotCode,
		CapabilityID:   req.CapabilityID,
		Params: catalog.TaskRequestParams{
			Prompt:              req.Prompt,
			AspectRatio:         req.AspectRatio,
			Resolution:          req.Resolution,
			ReferenceImageCount: req.ReferenceImageCount,
			RequiresInpaintMask: req.RequiresInpaintMask,
			Extra:               req.Extra,
		},
	})
	if err != nil {
		return "", err
	}
	return t.ID, nil
}

type audioTaskBridge struct {
	svc *catalogapp.Service
}

func (b audioTaskBridge) DispatchTask(ctx context.Context, actor iam.SubjectContext, req audioapp.TaskDispatchRequest) (string, error) {
	t, _, err := b.svc.SubmitTask(ctx, actor, catalogapp.SubmitTaskInput{
		IdempotencyKey: req.IdempotencyKey,
		WorkspaceID:    req.WorkspaceID,
		SlotCode:       req.SlotCode,
		Params: catalog.TaskRequestParams{
			Prompt: req.Prompt,
			Extra:  req.Extra,
		},
	})
	if err != nil {
		return "", err
	}
	return t.ID, nil
}

type dramaTaskBridge struct {
	svc *catalogapp.Service
}

func (b dramaTaskBridge) DispatchTask(ctx context.Context, actor iam.SubjectContext, req dramaapp.TaskDispatchRequest) (string, error) {
	t, _, err := b.svc.SubmitTask(ctx, actor, catalogapp.SubmitTaskInput{
		IdempotencyKey: req.IdempotencyKey,
		WorkspaceID:    req.WorkspaceID,
		SlotCode:       req.SlotCode,
		Params: catalog.TaskRequestParams{
			Prompt:              req.Prompt,
			AspectRatio:         req.AspectRatio,
			ReferenceImageCount: req.ReferenceImageCount,
			Extra:               req.Extra,
		},
	})
	if err != nil {
		return "", err
	}
	return t.ID, nil
}

type editorRenderBridge struct {
	svc *catalogapp.Service
}

func (b editorRenderBridge) DispatchRenderTask(ctx context.Context, actor iam.SubjectContext, req editorapp.RenderDispatchRequest) (string, error) {
	t, _, err := b.svc.SubmitLocalTask(ctx, actor, catalogapp.SubmitLocalTaskInput{
		IdempotencyKey: req.IdempotencyKey,
		WorkspaceID:    req.WorkspaceID,
		Kind:           "editor.render_mp4",
		Params: catalog.TaskRequestParams{
			Prompt: req.Title,
			Extra:  req.Extra,
		},
	})
	if err != nil {
		return "", err
	}
	return t.ID, nil
}

type dramaEditorBridge struct {
	svc *editorapp.Service
}

func (b dramaEditorBridge) ImportDramaEpisode(ctx context.Context, actor iam.SubjectContext, workspaceID, title string, clips []drama.PushTimelineClip) (string, error) {
	in := make([]editorapp.DramaClipImport, 0, len(clips))
	for _, c := range clips {
		in = append(in, editorapp.DramaClipImport{
			ShotID:      c.ShotID,
			Title:       c.Title,
			MediaURL:    c.MediaURL,
			DurationMS:  c.DurationMS,
			Dialogue:    c.Dialogue,
			VoiceID:     c.VoiceID,
			AspectRatio: c.AspectRatio,
		})
	}
	proj, err := b.svc.ImportFromDrama(ctx, actor, workspaceID, title, in)
	if err != nil {
		return "", err
	}
	return proj.ID, nil
}

type avatarTaskBridge struct {
	svc *catalogapp.Service
}

func (b avatarTaskBridge) DispatchTask(ctx context.Context, actor iam.SubjectContext, req avatarapp.TaskDispatchRequest) (string, error) {
	t, _, err := b.svc.SubmitTask(ctx, actor, catalogapp.SubmitTaskInput{
		IdempotencyKey: req.IdempotencyKey,
		WorkspaceID:    req.WorkspaceID,
		SlotCode:       req.SlotCode,
		Params: catalog.TaskRequestParams{
			Prompt: req.Prompt,
			Extra:  req.Extra,
		},
	})
	if err != nil {
		return "", err
	}
	return t.ID, nil
}

func splitNonEmpty(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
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
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return tracer.Close(ctx)
	}, nil
}
