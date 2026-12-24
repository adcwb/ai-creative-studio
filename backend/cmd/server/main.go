package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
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
	"github.com/adcwb/ai-creative-studio/backend/internal/app/connectorapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/douyinapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/dramaapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/editorapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/healthapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/drama"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/compute"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/connectors"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/crypto"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/douyincli"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/einort"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/envelope"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/mcpgw"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/mediaengine/jianying"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/postgres"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/providers"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/deployconfig"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/diagnostics"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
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

	component = "blob_storage"
	blobStore, blobBackend, blobErr := blob.OpenFromEnv(filepath.Join(env("DATA_DIR", "./data"), "blobs"))
	if blobErr != nil {
		slog.Warn("server blob store unavailable; /api/v1/media disabled", "error", blobErr)
	} else {
		slog.Info("server blob storage ready", "backend", blobBackend)
		if prober, ok := blobStore.(interface{ Probe(context.Context) error }); ok && blobBackend == "s3" {
			probeCtx, cancelProbe := context.WithTimeout(ctx, 5*time.Second)
			if probeErr := prober.Probe(probeCtx); probeErr != nil {
				slog.Warn("s3 bucket probe failed; verify BLOB_S3_ENDPOINT, BLOB_S3_BUCKET, and credentials", "backend", blobBackend, "reason", blob.ClassifyError(probeErr))
			}
			cancelProbe()
		}
	}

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
	dataDir := env("DATA_DIR", "./data")
	douyinRunner := douyincli.NewRunner(dataDir)
	douyinInstaller := douyincli.NewInstaller(dataDir)
	douyinService := douyinapp.NewService(
		douyinRunner,
		douyinInstaller,
		cryptoTokenGenerator{},
	)
	connectorService := connectorapp.NewService(
		connectors.NewDefaultRegistry(dataDir, douyinRunner, douyinInstaller),
		connectors.NewFileStateStore(dataDir),
		cryptoTokenGenerator{},
	)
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
		wsChecker := workspaceAccessAdapter{repo: iamRepo}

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
		catalogService.SetWorkspaceChecker(wsChecker)
		mcpClient := mcpgw.NewClient(nil)
		einoRuntime := einort.NewRuntime(catalogService, mcpClient, postgres.NewAgentCheckPointStore(pool))
		einoRuntime.SetImageGenerator(directorImageGenerator(catalogService))
		einoRuntime.SetDouyinTools(directorDouyinTools(douyinService))
		einoRuntime.SetConnectorTools(directorConnectorTools(connectorService))
		douyinService.SetAuditWriter(iamRepo)
		connectorService.SetAuditWriter(iamRepo)
		agentService = agentapp.NewService(
			postgres.NewAgentRepo(pool),
			agCipher,
			mcpClient,
			einoRuntime,
			cryptoTokenGenerator{},
		)
		agentService.SetAuditWriter(iamRepo)
		agentService.SetStudioOpsStore(postgres.NewWorkflowRepo(pool))
		agentService.SetWorkflowDispatcher(workflowTaskBridge{svc: catalogService})

		canvasService = canvasapp.NewService(postgres.NewCanvasRepo(pool), catalogTaskBridge{svc: catalogService}, cryptoTokenGenerator{})
		canvasService.SetWorkspaceChecker(wsChecker)
		canvasService.SetTaskStatusReader(canvasTaskStatusAdapter{svc: catalogService})
		if blobStore != nil {
			canvasService.SetBlobReader(blobStore)
		}
		audioService = audioapp.NewService(postgres.NewAudioRepo(pool), audioTaskBridge{svc: catalogService}, cryptoTokenGenerator{})
		if blobStore != nil {
			audioService.SetBlobReader(blobStore)
		}
		var zipExporter editorapp.DraftExporter = jianying.NewBuilder()
		if blobStore != nil {
			zipExporter = jianying.NewBuilderWithBlob(blobStore)
		}
		editorService = editorapp.NewService(postgres.NewEditorRepo(pool), zipExporter, editorRenderBridge{svc: catalogService}, cryptoTokenGenerator{})
		editorService.SetWorkspaceChecker(wsChecker)
		editorService.SetRoughCutPlanner(einort.NewDramaScriptGenerator(catalogService, nil))
		dramaTB := dramaTaskBridge{svc: catalogService}
		dramaService = dramaapp.NewService(postgres.NewDramaRepo(pool), dramaTB, dramaEditorBridge{svc: editorService}, cryptoTokenGenerator{})
		dramaService.SetScriptGenerator(einort.NewDramaScriptGenerator(catalogService, nil))
		dramaService.SetWorkspaceChecker(wsChecker)
		dramaService.SetTaskStatusReader(dramaTB)
		avatarService = avatarapp.NewService(postgres.NewAvatarRepo(pool), avatarTaskBridge{svc: catalogService}, cryptoTokenGenerator{})
		assetRepo := postgres.NewAssetRepo(pool)
		assetService = assetapp.NewService(assetRepo, cryptoTokenGenerator{})
		assetService.SetReferenceFinder(assetRepo)
		assetService.SetWorkspaceChecker(wsChecker)
		einoRuntime.SetDomainTools(directorDomainTools(canvasService, dramaService, editorService, catalogService))
		catalogService.SetAssetMediaAuthorizer(assetService.AuthorizeMediaKey)
		einoRuntime.SetImageResolver(directorImageResolver(blobStore, assetService, catalogService))
		if blobStore != nil {
			assetService.SetBlobTransfer(assetBlobAdapter{store: blobStore})
			mirrorClient := &http.Client{
				Timeout: 5 * time.Minute,
				CheckRedirect: func(req *http.Request, via []*http.Request) error {
					if len(via) >= 10 {
						return errors.New("too many redirects")
					}
					return netguard.ValidateOutboundEndpoint(req.URL.String())
				},
			}
			assetService.SetMediaMirror(assetMediaMirror{store: blobStore, client: mirrorClient})
		}
	}

	component = "http"
	var mediaStore httpapi.MediaStore
	if blobStore != nil {
		mediaStore = serverMediaStore{store: blobStore}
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
		DouyinService:     douyinService,
		ConnectorService:  connectorService,
		MediaStore:        mediaStore,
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

type workspaceAccessAdapter struct {
	repo *postgres.IAMRepo
}

func (a workspaceAccessAdapter) CanAccessWorkspace(ctx context.Context, actor iam.SubjectContext, workspaceID string) (bool, error) {
	if actor.Access.IsSuperAdmin {
		return true, nil
	}
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		return true, nil
	}
	list, err := a.repo.ListWorkspacesForUser(ctx, actor.UserID)
	if err != nil {
		return false, err
	}
	for _, ws := range list {
		if ws.ID == wsID {
			return true, nil
		}
	}
	return false, nil
}

type serverMediaStore struct {
	store blob.Store
}

func (s serverMediaStore) GetStream(ctx context.Context, key string) (io.ReadCloser, error) {
	return s.store.GetStream(ctx, key)
}

func (s serverMediaStore) Delete(ctx context.Context, key string) error {
	return s.store.Delete(ctx, key)
}

func (s serverMediaStore) StatObject(ctx context.Context, key string) (int64, string, error) {
	info, err := s.store.Stat(ctx, key)
	if err != nil {
		return 0, "", err
	}
	return info.SizeBytes, info.ContentType, nil
}

func (s serverMediaStore) GetRangeStream(ctx context.Context, key string, start, end int64) (io.ReadCloser, int64, string, error) {
	rc, info, err := s.store.GetRange(ctx, key, start, end)
	if err != nil {
		return nil, 0, "", err
	}
	return rc, info.SizeBytes, info.ContentType, nil
}

func (s serverMediaStore) PutObject(ctx context.Context, key string, r io.Reader, contentType string) (int64, error) {
	info, err := s.store.PutStream(ctx, key, r, contentType)
	if err != nil {
		return 0, err
	}
	return info.SizeBytes, nil
}

type assetBlobAdapter struct {
	store blob.Store
}

func (a assetBlobAdapter) PutStream(ctx context.Context, key string, r io.Reader, contentType string) (assetapp.BlobObjectInfo, error) {
	info, err := a.store.PutStream(ctx, key, r, contentType)
	if err != nil {
		return assetapp.BlobObjectInfo{}, err
	}
	return assetapp.BlobObjectInfo{Key: info.Key, ContentType: info.ContentType, SizeBytes: info.SizeBytes}, nil
}

func (a assetBlobAdapter) GetStream(ctx context.Context, key string) (io.ReadCloser, error) {
	return a.store.GetStream(ctx, key)
}

func (a assetBlobAdapter) Stat(ctx context.Context, key string) (assetapp.BlobObjectInfo, error) {
	info, err := a.store.Stat(ctx, key)
	if err != nil {
		return assetapp.BlobObjectInfo{}, err
	}
	return assetapp.BlobObjectInfo{Key: info.Key, ContentType: info.ContentType, SizeBytes: info.SizeBytes}, nil
}

func (a assetBlobAdapter) Delete(ctx context.Context, key string) error {
	return a.store.Delete(ctx, key)
}

type assetMediaMirror struct {
	store  blob.Store
	client *http.Client
}

func safeAssetSegment(raw, fallback string) string {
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

func extForMirroredContentType(ct string) string {
	lower := strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	switch lower {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/png":
		return ".png"
	case "video/mp4":
		return ".mp4"
	case "audio/mpeg":
		return ".mp3"
	case "audio/wav", "audio/x-wav", "audio/wave":
		return ".wav"
	case "audio/ogg":
		return ".ogg"
	default:
		return ".bin"
	}
}

func (m assetMediaMirror) MirrorExternalMedia(ctx context.Context, workspaceID, assetID, rawURL string) (assetapp.MirroredMedia, error) {
	if m.store == nil {
		return assetapp.MirroredMedia{}, errors.New("blob store unavailable")
	}
	if err := netguard.ValidateOutboundEndpoint(rawURL); err != nil {
		return assetapp.MirroredMedia{}, err
	}
	client := m.client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	const maxMirrorBytes = 64 << 20
	var lastErr error
	backoffs := []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond}
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(backoffs[attempt-1])
			select {
			case <-ctx.Done():
				timer.Stop()
				return assetapp.MirroredMedia{}, ctx.Err()
			case <-timer.C:
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return assetapp.MirroredMedia{}, err
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxMirrorBytes+1))
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("download status %d", resp.StatusCode)
			continue
		}
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if len(data) == 0 || int64(len(data)) > maxMirrorBytes {
			return assetapp.MirroredMedia{}, errors.New("mirrored media empty or exceeds 64 MiB")
		}
		ct := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
		if ct == "" || ct == "application/octet-stream" {
			ct = http.DetectContentType(data)
		}
		if !strings.HasPrefix(ct, "image/") && !strings.HasPrefix(ct, "video/") && !strings.HasPrefix(ct, "audio/") {
			return assetapp.MirroredMedia{}, fmt.Errorf("unsupported media type %s", ct)
		}
		ext := extForMirroredContentType(ct)
		key := fmt.Sprintf("assets/%s/%s%s", safeAssetSegment(workspaceID, "ws_default"), safeAssetSegment(assetID, "ast"), ext)
		info, putErr := m.store.PutStream(ctx, key, bytes.NewReader(data), ct)
		if putErr != nil {
			lastErr = putErr
			continue
		}
		sum := sha256.Sum256(data)
		return assetapp.MirroredMedia{
			MediaURL:    "/api/v1/media/" + info.Key,
			StorageKey:  info.Key,
			SHA256:      hex.EncodeToString(sum[:]),
			ContentType: info.ContentType,
			SizeBytes:   info.SizeBytes,
		}, nil
	}
	if lastErr == nil {
		lastErr = errors.New("mirror failed")
	}
	return assetapp.MirroredMedia{}, lastErr
}

type catalogTaskBridge struct {
	svc *catalogapp.Service
}

func (b catalogTaskBridge) ValidateTask(ctx context.Context, actor iam.SubjectContext, req canvasapp.TaskDispatchRequest) (string, error) {
	_, _, params, err := b.svc.ValidateTaskInput(ctx, actor, catalogapp.SubmitTaskInput{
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
	return params.Resolution, nil
}

func (b catalogTaskBridge) CancelTask(ctx context.Context, actor iam.SubjectContext, taskID string) error {
	_, err := b.svc.CancelTask(ctx, actor, taskID)
	return err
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

type canvasTaskStatusAdapter struct {
	svc *catalogapp.Service
}

func (a canvasTaskStatusAdapter) GetTaskStatus(ctx context.Context, actor iam.SubjectContext, workspaceID, taskID string) (*canvasapp.TaskStatusSnapshot, error) {
	t, err := a.svc.GetTaskForWorkspace(ctx, actor, workspaceID, taskID)
	if err != nil || t == nil {
		return nil, err
	}
	snap := &canvasapp.TaskStatusSnapshot{
		TaskID:       t.ID,
		Status:       string(t.Status),
		ErrorMessage: t.ErrorMessage,
	}
	if t.Result != nil {
		if u, ok := t.Result["media_url"].(string); ok && strings.TrimSpace(u) != "" {
			snap.MediaURL = strings.TrimSpace(u)
		} else if u, ok := t.Result["output_url"].(string); ok && strings.TrimSpace(u) != "" {
			snap.MediaURL = strings.TrimSpace(u)
		}
		if mc, ok := t.Result["model_code"].(string); ok {
			snap.ModelCode = strings.TrimSpace(mc)
		}
		if lms, ok := t.Result["latency_ms"].(float64); ok {
			snap.LatencyMS = int(lms)
		}
	}
	return snap, nil
}

type workflowTaskBridge struct {
	svc *catalogapp.Service
}

func (b workflowTaskBridge) DispatchWorkflowTask(ctx context.Context, actor iam.SubjectContext, workspaceID, workflowRunID, title, brief, aspectRatio string, enabledSteps []string) (string, error) {
	t, _, err := b.svc.SubmitLocalTask(ctx, actor, catalogapp.SubmitLocalTaskInput{
		IdempotencyKey: "wf-run-" + workflowRunID,
		WorkspaceID:    workspaceID,
		Kind:           "workflow.execute",
		Params: catalog.TaskRequestParams{
			Prompt:      brief,
			AspectRatio: aspectRatio,
			Extra: map[string]any{
				"workflow_run_id": workflowRunID,
				"title":           title,
				"enabled_steps":   enabledSteps,
			},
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
	if req.SlotCode == "audio.sfx_generate" {
		t, _, err := b.svc.SubmitLocalTask(ctx, actor, catalogapp.SubmitLocalTaskInput{
			IdempotencyKey: req.IdempotencyKey,
			WorkspaceID:    req.WorkspaceID,
			Kind:           req.SlotCode,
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
			DurationSeconds:     req.DurationSeconds,
			ReferenceImageCount: req.ReferenceImageCount,
			Extra:               req.Extra,
		},
	})
	if err != nil {
		return "", err
	}
	return t.ID, nil
}

func (b dramaTaskBridge) GetTaskStatus(ctx context.Context, actor iam.SubjectContext, workspaceID, taskID string) (*dramaapp.TaskStatusSnapshot, error) {
	t, err := b.svc.GetTaskForWorkspace(ctx, actor, workspaceID, taskID)
	if err != nil || t == nil {
		return nil, err
	}
	snap := &dramaapp.TaskStatusSnapshot{
		TaskID:       t.ID,
		Status:       string(t.Status),
		ErrorMessage: t.ErrorMessage,
	}
	if t.Result != nil {
		if u, ok := t.Result["media_url"].(string); ok && strings.TrimSpace(u) != "" {
			snap.MediaURL = strings.TrimSpace(u)
		} else if u, ok := t.Result["output_url"].(string); ok && strings.TrimSpace(u) != "" {
			snap.MediaURL = strings.TrimSpace(u)
		}
		if mc, ok := t.Result["model_code"].(string); ok {
			snap.ModelCode = strings.TrimSpace(mc)
		}
		if lf, ok := t.Result["last_frame_url"].(string); ok && strings.TrimSpace(lf) != "" {
			snap.LastFrameURL = strings.TrimSpace(lf)
		}
		switch d := t.Result["duration_ms"].(type) {
		case float64:
			if d > 0 {
				snap.DurationMS = int(d)
			}
		case int:
			if d > 0 {
				snap.DurationMS = d
			}
		case int64:
			if d > 0 {
				snap.DurationMS = int(d)
			}
		}
	}
	return snap, nil
}

type editorRenderBridge struct {
	svc *catalogapp.Service
}

func (b editorRenderBridge) DispatchRenderTask(ctx context.Context, actor iam.SubjectContext, req editorapp.RenderDispatchRequest) (string, error) {
	extra := make(map[string]any, len(req.Extra)+1)
	for k, v := range req.Extra {
		extra[k] = v
	}
	if strings.TrimSpace(req.ProjectID) != "" {
		extra["project_id"] = req.ProjectID
	}
	t, _, err := b.svc.SubmitLocalTask(ctx, actor, catalogapp.SubmitLocalTaskInput{
		IdempotencyKey: req.IdempotencyKey,
		WorkspaceID:    req.WorkspaceID,
		Kind:           "editor.render_mp4",
		Params: catalog.TaskRequestParams{
			Prompt: req.Title,
			Extra:  extra,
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
	proj, err := b.svc.ImportFromDrama(ctx, actor, workspaceID, title, editorDramaClips(clips))
	if err != nil {
		return "", err
	}
	return proj.ID, nil
}

func (b dramaEditorBridge) ApplyDramaMedia(ctx context.Context, actor iam.SubjectContext, workspaceID, projectID string, clips []drama.PushTimelineClip) error {
	return b.svc.ApplyDramaMedia(ctx, actor, workspaceID, projectID, editorDramaClips(clips))
}

func editorDramaClips(clips []drama.PushTimelineClip) []editorapp.DramaClipImport {
	in := make([]editorapp.DramaClipImport, 0, len(clips))
	for _, c := range clips {
		in = append(in, editorapp.DramaClipImport{
			ShotID:        c.ShotID,
			Title:         c.Title,
			MediaURL:      c.MediaURL,
			HasVideo:      c.HasVideo,
			DurationMS:    c.DurationMS,
			Dialogue:      c.Dialogue,
			VoiceID:       c.VoiceID,
			VoiceAudioURL: c.VoiceAudioURL,
			AspectRatio:   c.AspectRatio,
		})
	}
	return in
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
