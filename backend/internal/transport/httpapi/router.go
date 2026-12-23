package httpapi

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"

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
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/deployconfig"
)

type sessionContextKey struct{}

// MediaStore provides streaming retrieval and deletion of persisted media objects (S3/MinIO or local blobs).
type MediaStore interface {
	GetStream(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// MediaRangeStore is an optional extension on MediaStore supporting stat and byte-range streaming.
type MediaRangeStore interface {
	StatObject(ctx context.Context, key string) (sizeBytes int64, contentType string, err error)
	GetRangeStream(ctx context.Context, key string, start, end int64) (rc io.ReadCloser, totalSize int64, contentType string, err error)
}

// MediaWriteStore is an optional extension on MediaStore supporting object writes (for chunked upload assembly).
type MediaWriteStore interface {
	PutObject(ctx context.Context, key string, r io.Reader, contentType string) (sizeBytes int64, err error)
}

// RouterConfig provides dependencies and security settings for the HTTP router.
type RouterConfig struct {
	HealthService     *healthapp.Service
	IAMService        *iamapp.Service
	CatalogService    *catalogapp.Service
	AgentService      *agentapp.Service
	CanvasService     *canvasapp.Service
	AudioService      *audioapp.Service
	DramaService      *dramaapp.Service
	EditorService     *editorapp.Service
	AvatarService     *avatarapp.Service
	AssetService      *assetapp.Service
	DouyinService     *douyinapp.Service
	ConnectorService  *connectorapp.Service
	MediaStore        MediaStore
	ConfigStore       *deployconfig.Store
	TrustedOrigins    map[string]bool
	OriginErr         error
	SecureCookie      bool
	TrustedProxyCIDRs []string
}

// NewRouter constructs the v2 /api/v1 HTTP handler with diagnostics, Origin, session, and CSRF middleware.
func NewRouter(cfg RouterConfig) http.Handler {
	healthSvc := cfg.HealthService
	if healthSvc == nil {
		healthSvc = healthapp.NewService(BuildRevision, nil)
	}
	trustedProxies := parseProxyCIDRs(cfg.TrustedProxyCIDRs)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/healthz", handleHealthz(healthSvc))

	// Auth & session routes
	mux.HandleFunc("GET /api/v1/auth/session", handleGetSession(cfg.IAMService, cfg.SecureCookie))
	mux.HandleFunc("POST /api/v1/auth/register", handleRegister(cfg.IAMService, cfg.SecureCookie, trustedProxies))
	mux.HandleFunc("POST /api/v1/auth/login", handleLogin(cfg.IAMService, cfg.SecureCookie, trustedProxies))
	mux.HandleFunc("POST /api/v1/auth/logout", handleLogout(cfg.IAMService, cfg.SecureCookie, trustedProxies))

	// Workspaces & Enterprise Asset Library routes
	mux.HandleFunc("GET /api/v1/workspaces", handleListWorkspaces(cfg.IAMService))
	mux.HandleFunc("GET /api/v1/assets", handleListAssets(cfg.AssetService))
	mux.HandleFunc("GET /api/v1/assets/references", handleListAssetReferences(cfg.AssetService))
	mux.HandleFunc("POST /api/v1/assets", handleCreateAsset(cfg.AssetService))
	mux.HandleFunc("DELETE /api/v1/assets/{id}", handleDeleteAsset(cfg.AssetService))
	mux.HandleFunc("POST /api/v1/assets/uploads", handleInitUpload(cfg.AssetService))
	mux.HandleFunc("GET /api/v1/assets/uploads/{id}", handleGetUpload(cfg.AssetService))
	mux.HandleFunc("PUT /api/v1/assets/uploads/{id}/parts/{partNumber}", handleUploadPart(cfg.AssetService))
	mux.HandleFunc("POST /api/v1/assets/uploads/{id}/complete", handleCompleteUpload(cfg.AssetService))
	mux.HandleFunc("DELETE /api/v1/assets/uploads/{id}", handleCancelUpload(cfg.AssetService))
	mux.HandleFunc("GET /api/v1/media/{key...}", handleGetMedia(cfg.MediaStore, cfg.AssetService, cfg.CatalogService))

	// Admin IAM routes (self-registration only: NO POST /users, NO /users/import)
	mux.HandleFunc("GET /api/v1/admin/iam/departments", handleListDepartments(cfg.IAMService))
	mux.HandleFunc("POST /api/v1/admin/iam/departments", handleCreateDepartment(cfg.IAMService, trustedProxies))
	mux.HandleFunc("PATCH /api/v1/admin/iam/departments/{id}", handleUpdateDepartment(cfg.IAMService, trustedProxies))
	mux.HandleFunc("DELETE /api/v1/admin/iam/departments/{id}", handleDeleteDepartment(cfg.IAMService, trustedProxies))

	mux.HandleFunc("GET /api/v1/admin/iam/users", handleListUsers(cfg.IAMService))
	mux.HandleFunc("PATCH /api/v1/admin/iam/users/{id}", handleUpdateUserAssignment(cfg.IAMService, trustedProxies))

	mux.HandleFunc("GET /api/v1/admin/iam/groups", handleListGroups(cfg.IAMService))
	mux.HandleFunc("POST /api/v1/admin/iam/groups", handleCreateGroup(cfg.IAMService, trustedProxies))
	mux.HandleFunc("PATCH /api/v1/admin/iam/groups/{id}", handleUpdateGroup(cfg.IAMService, trustedProxies))
	mux.HandleFunc("GET /api/v1/admin/iam/groups/{id}/members", handleListGroupMembers(cfg.IAMService))
	mux.HandleFunc("PUT /api/v1/admin/iam/groups/{id}/members", handleSetGroupMembers(cfg.IAMService, trustedProxies))

	mux.HandleFunc("GET /api/v1/admin/iam/roles", handleListRoles(cfg.IAMService))
	mux.HandleFunc("POST /api/v1/admin/iam/roles", handleCreateRole(cfg.IAMService, trustedProxies))
	mux.HandleFunc("PATCH /api/v1/admin/iam/roles/{id}", handleUpdateRole(cfg.IAMService, trustedProxies))

	mux.HandleFunc("GET /api/v1/admin/iam/permissions", handleListPermissions(cfg.IAMService))
	mux.HandleFunc("GET /api/v1/admin/iam/audit-logs", handleListAuditLogs(cfg.IAMService))
	mux.HandleFunc("GET /api/v1/admin/system/config", handleGetSystemConfig(cfg.ConfigStore))
	mux.HandleFunc("PATCH /api/v1/admin/system/config", handleSaveSystemConfig(cfg.ConfigStore, cfg.IAMService, trustedProxies))

	// Phase 2: Four-layer model catalog, GPU compute pool & task queue routes
	mux.HandleFunc("GET /api/v1/catalog/slots", handleListSlots(cfg.CatalogService, false))
	mux.HandleFunc("GET /api/v1/tasks", handleListTasks(cfg.CatalogService, false))
	mux.HandleFunc("POST /api/v1/tasks", handleSubmitTask(cfg.CatalogService))
	mux.HandleFunc("GET /api/v1/tasks/{id}", handleGetTask(cfg.CatalogService))
	mux.HandleFunc("DELETE /api/v1/tasks/{id}", handleDeleteTask(cfg.CatalogService, cfg.MediaStore))
	mux.HandleFunc("POST /api/v1/tasks/{id}/cancel", handleCancelTask(cfg.CatalogService))
	mux.HandleFunc("POST /api/v1/tasks/{id}/retry", handleRetryTask(cfg.CatalogService))

	mux.HandleFunc("GET /api/v1/admin/catalog/providers", handleListProviders(cfg.CatalogService))
	mux.HandleFunc("POST /api/v1/admin/catalog/providers", handleCreateProvider(cfg.CatalogService))
	mux.HandleFunc("PATCH /api/v1/admin/catalog/providers/{id}", handleUpdateProvider(cfg.CatalogService))
	mux.HandleFunc("DELETE /api/v1/admin/catalog/providers/{id}", handleDeleteProvider(cfg.CatalogService))
	mux.HandleFunc("POST /api/v1/admin/catalog/providers/{id}/probe", handleProbeProvider(cfg.CatalogService))
	mux.HandleFunc("GET /api/v1/admin/catalog/providers/{id}/models", handleDiscoverProviderModels(cfg.CatalogService))
	mux.HandleFunc("POST /api/v1/admin/catalog/providers/{id}/sync-models", handleSyncProviderModels(cfg.CatalogService))

	mux.HandleFunc("GET /api/v1/admin/catalog/nodes", handleListComputeNodes(cfg.CatalogService))
	mux.HandleFunc("POST /api/v1/admin/catalog/nodes", handleCreateComputeNode(cfg.CatalogService))
	mux.HandleFunc("PATCH /api/v1/admin/catalog/nodes/{id}", handleUpdateComputeNode(cfg.CatalogService))
	mux.HandleFunc("POST /api/v1/admin/catalog/nodes/{id}/heartbeat", handleNodeHeartbeat(cfg.CatalogService))
	mux.HandleFunc("POST /api/v1/admin/catalog/nodes/{id}/probe", handleProbeComputeNode(cfg.CatalogService))

	mux.HandleFunc("GET /api/v1/admin/catalog/models", handleListModels(cfg.CatalogService))
	mux.HandleFunc("POST /api/v1/admin/catalog/models", handleCreateModel(cfg.CatalogService))
	mux.HandleFunc("PATCH /api/v1/admin/catalog/models/{id}", handleUpdateModel(cfg.CatalogService))
	mux.HandleFunc("POST /api/v1/admin/catalog/models/{id}/capabilities", handleUpsertCapability(cfg.CatalogService))

	mux.HandleFunc("GET /api/v1/admin/catalog/slots", handleListSlots(cfg.CatalogService, true))
	mux.HandleFunc("PUT /api/v1/admin/catalog/slots/{slotCode}", handleUpdateSlotBinding(cfg.CatalogService))

	mux.HandleFunc("GET /api/v1/admin/ops/tasks", handleListTasks(cfg.CatalogService, true))
	mux.HandleFunc("POST /api/v1/admin/ops/tasks/reclaim", handleReclaimTaskLeases(cfg.CatalogService))
	mux.HandleFunc("GET /api/v1/admin/ops/usage", handleListUsageSummaries(cfg.CatalogService))

	// Phase 2: Agent Skills, MCP gateway & Eino ADK Copilot runs
	mux.HandleFunc("GET /api/v1/agent/skills", handleListSkills(cfg.AgentService, false))
	mux.HandleFunc("GET /api/v1/agent/mcp", handleListMCPServers(cfg.AgentService, false))

	mux.HandleFunc("GET /api/v1/admin/agent/skills", handleListSkills(cfg.AgentService, true))
	mux.HandleFunc("POST /api/v1/admin/agent/skills", handleCreateSkill(cfg.AgentService))
	mux.HandleFunc("GET /api/v1/admin/agent/skills/{id}/versions", handleListSkillVersions(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/admin/agent/skills/{id}/versions", handlePublishSkillVersion(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/admin/agent/skills/{id}/dry-run", handleDryRunSkill(cfg.AgentService))

	mux.HandleFunc("GET /api/v1/admin/agent/mcp", handleListMCPServers(cfg.AgentService, true))
	mux.HandleFunc("POST /api/v1/admin/agent/mcp", handleCreateMCPServer(cfg.AgentService))
	mux.HandleFunc("PATCH /api/v1/admin/agent/mcp/{id}", handleUpdateMCPServer(cfg.AgentService))
	mux.HandleFunc("DELETE /api/v1/admin/agent/mcp/{id}", handleDeleteMCPServer(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/admin/agent/mcp/{id}/probe", handleProbeMCPServer(cfg.AgentService))

	mux.HandleFunc("GET /api/v1/copilot/threads", handleListCopilotThreads(cfg.AgentService))
	mux.HandleFunc("GET /api/v1/copilot/threads/{id}", handleGetCopilotThread(cfg.AgentService))
	mux.HandleFunc("PATCH /api/v1/copilot/threads/{id}", handleRenameCopilotThread(cfg.AgentService))
	mux.HandleFunc("DELETE /api/v1/copilot/threads/{id}", handleDeleteCopilotThread(cfg.AgentService))
	mux.HandleFunc("GET /api/v1/copilot/runs", handleListCopilotRuns(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/copilot/runs", handleStartCopilotRun(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/copilot/runs/{id}/resume", handleResumeCopilotRun(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/copilot/runs/{id}/reject", handleRejectCopilotRun(cfg.AgentService))

	// Server-side Copywriting drafts, Creative Templates, Durable Workflows & Editable Agent Profiles
	mux.HandleFunc("GET /api/v1/copywriting/drafts", handleListCopywritingDrafts(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/copywriting/drafts", handleCreateCopywritingDraft(cfg.AgentService))
	mux.HandleFunc("PATCH /api/v1/copywriting/drafts/{id}", handleUpdateCopywritingDraft(cfg.AgentService))
	mux.HandleFunc("DELETE /api/v1/copywriting/drafts/{id}", handleDeleteCopywritingDraft(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/copywriting/compliance-check", handleCopywritingComplianceCheck(cfg.AgentService))

	mux.HandleFunc("GET /api/v1/workflows/templates", handleListCreativeTemplates(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/workflows/templates", handleCreateCreativeTemplate(cfg.AgentService))
	mux.HandleFunc("DELETE /api/v1/workflows/templates/{id}", handleDeleteCreativeTemplate(cfg.AgentService))

	mux.HandleFunc("GET /api/v1/workflows/runs", handleListWorkflowRuns(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/workflows/runs", handleStartWorkflowRun(cfg.AgentService))
	mux.HandleFunc("GET /api/v1/workflows/runs/{id}", handleGetWorkflowRun(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/workflows/runs/batch", handleStartBatchWorkflowRuns(cfg.AgentService))

	mux.HandleFunc("GET /api/v1/admin/agent/profiles", handleListAgentProfiles(cfg.AgentService))
	mux.HandleFunc("POST /api/v1/admin/agent/profiles", handleCreateAgentProfile(cfg.AgentService))
	mux.HandleFunc("PATCH /api/v1/admin/agent/profiles/{id}", handleUpdateAgentProfile(cfg.AgentService))
	mux.HandleFunc("DELETE /api/v1/admin/agent/profiles/{id}", handleDeleteAgentProfile(cfg.AgentService))

	// Built-in Douyin Open CLI integration routes
	mux.HandleFunc("GET /api/v1/admin/integrations/douyin/status", handleDouyinAdminStatus(cfg.DouyinService))
	mux.HandleFunc("POST /api/v1/admin/integrations/douyin/install", handleDouyinAdminInstall(cfg.DouyinService))
	mux.HandleFunc("GET /api/v1/integrations/douyin/status", handleDouyinUserStatus(cfg.DouyinService))
	mux.HandleFunc("POST /api/v1/integrations/douyin/auth/begin", handleDouyinAuthBegin(cfg.DouyinService))
	mux.HandleFunc("POST /api/v1/integrations/douyin/auth/complete", handleDouyinAuthComplete(cfg.DouyinService))
	mux.HandleFunc("POST /api/v1/integrations/douyin/auth/logout", handleDouyinAuthLogout(cfg.DouyinService))
	mux.HandleFunc("GET /api/v1/integrations/douyin/videos", handleDouyinListVideos(cfg.DouyinService))
	mux.HandleFunc("GET /api/v1/integrations/douyin/favorites", handleDouyinListFavorites(cfg.DouyinService))
	mux.HandleFunc("POST /api/v1/integrations/douyin/videos/text", handleDouyinExtractVideoText(cfg.DouyinService))
	mux.HandleFunc("POST /api/v1/integrations/douyin/publish-prep", handleDouyinPublishPrep(cfg.DouyinService))

	// Unified Connector Hub routes (Douyin, Feishu lark-cli, Xiaohongshu xhs-cli, etc.)
	mux.HandleFunc("GET /api/v1/admin/connectors", handleListAdminConnectors(cfg.ConnectorService))
	mux.HandleFunc("POST /api/v1/admin/connectors/{code}/install", handleInstallConnector(cfg.ConnectorService))
	mux.HandleFunc("PATCH /api/v1/admin/connectors/{code}", handleUpdateConnectorConfig(cfg.ConnectorService))
	mux.HandleFunc("GET /api/v1/connectors", handleListUserConnectors(cfg.ConnectorService))
	mux.HandleFunc("POST /api/v1/connectors/{code}/auth/begin", handleConnectorAuthBegin(cfg.ConnectorService))
	mux.HandleFunc("POST /api/v1/connectors/{code}/auth/complete", handleConnectorAuthComplete(cfg.ConnectorService))
	mux.HandleFunc("POST /api/v1/connectors/{code}/auth/logout", handleConnectorAuthLogout(cfg.ConnectorService))
	mux.HandleFunc("GET /api/v1/connectors/{code}/oauth/callback", handleConnectorOAuthCallback(cfg.ConnectorService))
	mux.HandleFunc("GET /api/v1/connectors/{code}/resources", handleConnectorListResources(cfg.ConnectorService))
	mux.HandleFunc("POST /api/v1/connectors/{code}/resources/read", handleConnectorReadResource(cfg.ConnectorService))
	mux.HandleFunc("POST /api/v1/connectors/{code}/publish-prep", handleConnectorPublishPrep(cfg.ConnectorService))

	// Phase 3: Infinite Design Canvas (/studio/canvas) routes
	mux.HandleFunc("GET /api/v1/canvas/boards", handleListCanvasBoards(cfg.CanvasService))
	mux.HandleFunc("POST /api/v1/canvas/boards", handleCreateCanvasBoard(cfg.CanvasService))
	mux.HandleFunc("GET /api/v1/canvas/boards/{id}", handleGetCanvasBoard(cfg.CanvasService))
	mux.HandleFunc("PATCH /api/v1/canvas/boards/{id}", handleRenameCanvasBoard(cfg.CanvasService))
	mux.HandleFunc("DELETE /api/v1/canvas/boards/{id}", handleDeleteCanvasBoard(cfg.CanvasService))
	mux.HandleFunc("POST /api/v1/canvas/boards/{id}/duplicate", handleDuplicateCanvasBoard(cfg.CanvasService))
	mux.HandleFunc("POST /api/v1/canvas/boards/{id}/nodes", handleCreateCanvasNode(cfg.CanvasService))
	mux.HandleFunc("PATCH /api/v1/canvas/boards/{id}/nodes/{nodeId}", handleUpdateCanvasNode(cfg.CanvasService))
	mux.HandleFunc("DELETE /api/v1/canvas/boards/{id}/nodes/{nodeId}", handleDeleteCanvasNode(cfg.CanvasService))
	mux.HandleFunc("PUT /api/v1/canvas/boards/{id}/nodes/{nodeId}/layers", handleUpdatePosterLayers(cfg.CanvasService))
	mux.HandleFunc("POST /api/v1/canvas/boards/{id}/edges", handleCreateCanvasEdge(cfg.CanvasService))
	mux.HandleFunc("DELETE /api/v1/canvas/boards/{id}/edges/{edgeId}", handleDeleteCanvasEdge(cfg.CanvasService))
	mux.HandleFunc("POST /api/v1/canvas/boards/{id}/generate", handleGenerateCanvasMultiModel(cfg.CanvasService))
	mux.HandleFunc("POST /api/v1/canvas/boards/{id}/nodes/{nodeId}/inpaint", handleCanvasInpaint(cfg.CanvasService))
	mux.HandleFunc("POST /api/v1/canvas/boards/{id}/nodes/{nodeId}/run-comfy", handleRunComfyNode(cfg.CanvasService))
	mux.HandleFunc("GET /api/v1/canvas/boards/{id}/export", handleExportCanvasPackage(cfg.CanvasService))

	// Phase 3: Voice & Audio Lab (/studio/audio) routes
	mux.HandleFunc("GET /api/v1/audio/voices", handleListVoices(cfg.AudioService))
	mux.HandleFunc("POST /api/v1/audio/voices", handleCloneVoice(cfg.AudioService))
	mux.HandleFunc("DELETE /api/v1/audio/voices/{id}", handleDeleteVoice(cfg.AudioService))
	mux.HandleFunc("GET /api/v1/audio/dubbing", handleListDubbingProjects(cfg.AudioService))
	mux.HandleFunc("POST /api/v1/audio/dubbing", handleCreateDubbingProject(cfg.AudioService))
	mux.HandleFunc("PUT /api/v1/audio/dubbing/{id}", handleUpdateDubbingProject(cfg.AudioService))
	mux.HandleFunc("DELETE /api/v1/audio/dubbing/{id}", handleDeleteDubbingProject(cfg.AudioService))
	mux.HandleFunc("GET /api/v1/audio/dubbing/{id}/export", handleExportDubbingBundle(cfg.AudioService))
	mux.HandleFunc("POST /api/v1/audio/dubbing/{id}/lines/{lineId}/synthesize", handleSynthesizeDubbingLine(cfg.AudioService))
	mux.HandleFunc("GET /api/v1/audio/transcripts", handleListTranscripts(cfg.AudioService))
	mux.HandleFunc("POST /api/v1/audio/transcripts", handleCreateTranscript(cfg.AudioService))
	mux.HandleFunc("PUT /api/v1/audio/transcripts/{id}/segments", handleUpdateTranscriptSegments(cfg.AudioService))
	mux.HandleFunc("GET /api/v1/audio/transcripts/{id}/export", handleExportTranscriptSubtitles(cfg.AudioService))
	mux.HandleFunc("POST /api/v1/audio/sound-effects/generate", handleGenerateSoundFX(cfg.AudioService))

	// Phase 4: Story Bible Drama Studio (/studio/drama) & Timeline Editor (/studio/editor) routes
	mux.HandleFunc("GET /api/v1/drama/series", handleListDramaSeries(cfg.DramaService))
	mux.HandleFunc("POST /api/v1/drama/series", handleCreateDramaSeries(cfg.DramaService))
	mux.HandleFunc("GET /api/v1/drama/series/{id}", handleGetDramaSeriesDetail(cfg.DramaService))
	mux.HandleFunc("PATCH /api/v1/drama/series/{id}", handleUpdateDramaSeries(cfg.DramaService))
	mux.HandleFunc("DELETE /api/v1/drama/series/{id}", handleDeleteDramaSeries(cfg.DramaService))
	mux.HandleFunc("PUT /api/v1/drama/series/{id}/assets", handleUpsertDramaAsset(cfg.DramaService))
	mux.HandleFunc("DELETE /api/v1/drama/series/{id}/assets/{assetId}", handleDeleteDramaAsset(cfg.DramaService))
	mux.HandleFunc("POST /api/v1/drama/series/{id}/episodes", handleCreateDramaEpisode(cfg.DramaService))
	mux.HandleFunc("PATCH /api/v1/drama/episodes/{id}", handleUpdateDramaEpisode(cfg.DramaService))
	mux.HandleFunc("DELETE /api/v1/drama/episodes/{id}", handleDeleteDramaEpisode(cfg.DramaService))
	mux.HandleFunc("POST /api/v1/drama/episodes/{id}/shots/reorder", handleReorderDramaShots(cfg.DramaService))
	mux.HandleFunc("POST /api/v1/drama/episodes/{id}/batch-generate", handleBatchGenerateDramaEpisode(cfg.DramaService))
	mux.HandleFunc("POST /api/v1/drama/series/{id}/generate-script", handleGenerateDramaFromScene(cfg.DramaService))
	mux.HandleFunc("GET /api/v1/drama/series/{id}/generation-runs", handleListDramaGenerationRuns(cfg.DramaService))
	mux.HandleFunc("GET /api/v1/drama/episodes/{id}/shots", handleListDramaShots(cfg.DramaService))
	mux.HandleFunc("PUT /api/v1/drama/episodes/{id}/shots", handleUpsertDramaShot(cfg.DramaService))
	mux.HandleFunc("DELETE /api/v1/drama/episodes/{id}/shots/{shotId}", handleDeleteDramaShot(cfg.DramaService))
	mux.HandleFunc("POST /api/v1/drama/episodes/{id}/generate-storyboard", handleGenerateDramaStoryboard(cfg.DramaService))
	mux.HandleFunc("POST /api/v1/drama/series/{id}/bible-draft", handleDraftStoryBible(cfg.DramaService))
	mux.HandleFunc("GET /api/v1/drama/episodes/{id}/continuity", handleCheckDramaContinuity(cfg.DramaService))
	mux.HandleFunc("POST /api/v1/drama/episodes/{id}/continuity/repair", handleRepairDramaContinuity(cfg.DramaService))
	mux.HandleFunc("POST /api/v1/drama/episodes/{id}/shots/{shotId}/generate", handleGenerateDramaShotCandidate(cfg.DramaService))
	mux.HandleFunc("POST /api/v1/drama/episodes/{id}/shots/{shotId}/select-candidate", handleSelectDramaShotCandidate(cfg.DramaService))
	mux.HandleFunc("POST /api/v1/drama/episodes/{id}/push-editor", handlePushDramaEpisodeToEditor(cfg.DramaService))

	mux.HandleFunc("GET /api/v1/editor/projects", handleListEditorProjects(cfg.EditorService))
	mux.HandleFunc("POST /api/v1/editor/projects", handleCreateEditorProject(cfg.EditorService))
	mux.HandleFunc("GET /api/v1/editor/projects/{id}", handleGetEditorProject(cfg.EditorService))
	mux.HandleFunc("GET /api/v1/editor/projects/{id}/storyboard-source", handleEditorStoryboardSource(cfg.EditorService, cfg.DramaService))
	mux.HandleFunc("PUT /api/v1/editor/projects/{id}", handleUpdateEditorProject(cfg.EditorService))
	mux.HandleFunc("DELETE /api/v1/editor/projects/{id}", handleDeleteEditorProject(cfg.EditorService))
	mux.HandleFunc("POST /api/v1/editor/projects/{id}/rough-cut", handleEditorRoughCut(cfg.EditorService))
	mux.HandleFunc("POST /api/v1/editor/projects/{id}/render", handleTriggerEditorRender(cfg.EditorService))
	mux.HandleFunc("GET /api/v1/editor/projects/{id}/export/jianying", handleExportJianYingDraft(cfg.EditorService))

	// Digital human admin-only studio & guard routes (strictly super_admin / avatar:* only)
	mux.HandleFunc("GET /api/v1/avatars/profiles", handleListAvatarProfiles(cfg.IAMService, cfg.AvatarService))
	mux.HandleFunc("POST /api/v1/avatars/profiles", handleCreateAvatarProfile(cfg.IAMService, cfg.AvatarService))
	mux.HandleFunc("GET /api/v1/avatars/jobs", handleListAvatarJobs(cfg.IAMService, cfg.AvatarService))
	mux.HandleFunc("POST /api/v1/avatars/jobs", handleCreateAvatarJob(cfg.IAMService, cfg.AvatarService))
	mux.HandleFunc("POST /api/v1/avatars/webrtc/signal", handleAvatarWebRTCSignal(cfg.IAMService, cfg.AvatarService))
	mux.HandleFunc("GET /api/v1/avatars/live", handleListAvatarLiveSessions(cfg.IAMService, cfg.AvatarService))
	mux.HandleFunc("POST /api/v1/avatars/live", handleStartAvatarLiveSession(cfg.IAMService, cfg.AvatarService))
	mux.HandleFunc("POST /api/v1/avatars/live/{id}/danmaku", handleEnqueueAvatarLiveDanmaku(cfg.IAMService, cfg.AvatarService))
	mux.HandleFunc("POST /api/v1/avatars/live/{id}/state", handleSwitchAvatarLiveState(cfg.IAMService, cfg.AvatarService))
	mux.HandleFunc("/api/v1/avatars", handleAvatarGuard(cfg.IAMService))
	mux.HandleFunc("/api/v1/avatars/{id...}", handleAvatarGuard(cfg.IAMService))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, http.StatusNotFound, "not_found", "接口不存在")
	})

	protected := WithSession(cfg.IAMService, WithCSRF(mux, sessionCSRFLookup))
	return WithDiagnostics(WithOrigin(cfg.TrustedOrigins, cfg.OriginErr)(protected))
}

// WithSession resolves the studio_session cookie into the request context when IAMService is configured.
func handleHealthz(svc *healthapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		report := svc.Check(r.Context())
		WriteJSON(w, http.StatusOK, report)
	}
}

func WithSession(svc *iamapp.Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if svc != nil && r.URL.Path != "/api/v1/healthz" {
			if raw := readSessionCookie(r); raw != "" {
				resolved, err := svc.ResolveSession(r.Context(), raw)
				if err == nil && resolved != nil {
					r = r.WithContext(context.WithValue(r.Context(), sessionContextKey{}, resolved))
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func sessionFromContext(ctx context.Context) *iamapp.ResolvedSession {
	s, _ := ctx.Value(sessionContextKey{}).(*iamapp.ResolvedSession)
	return s
}

func sessionCSRFLookup(r *http.Request) (string, bool) {
	s := sessionFromContext(r.Context())
	if s == nil {
		return "", false
	}
	return s.Session.CSRFToken, true
}

func readSessionCookie(r *http.Request) string {
	c, err := r.Cookie(SessionCookieName)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(c.Value)
}

func requireIAMService(w http.ResponseWriter, svc *iamapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "database_unavailable", "认证与组织服务尚未就绪，请检查数据库配置")
	return false
}

func writeIAMError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		status := iamErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		WriteFieldError(w, status, iamErr.Code, iamErr.Message, iamErr.Field)
		return
	}
	WriteError(w, http.StatusInternalServerError, "storage_error", "服务内部处理失败")
}

func parseProxyCIDRs(raw []string) []*net.IPNet {
	var out []*net.IPNet
	for _, entry := range raw {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		if _, netBlock, err := net.ParseCIDR(trimmed); err == nil {
			out = append(out, netBlock)
		}
	}
	return out
}

func extractRequestMeta(w http.ResponseWriter, r *http.Request, trustedProxies []*net.IPNet) iamapp.RequestMeta {
	reqID := w.Header().Get("X-Request-ID")
	if reqID == "" {
		if state, ok := r.Context().Value(diagnosticKey{}).(*requestDiagnostic); ok {
			reqID = state.id
		}
	}
	return iamapp.RequestMeta{
		RequestID: reqID,
		IPAddress: clientIPFromRequest(r, trustedProxies),
	}
}

func clientIPFromRequest(r *http.Request, trustedProxies []*net.IPNet) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	remoteIP := net.ParseIP(host)
	if remoteIP == nil {
		return host
	}
	if !ipInTrustedProxies(remoteIP, trustedProxies) {
		return remoteIP.String()
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := net.ParseIP(strings.TrimSpace(parts[i]))
			if candidate == nil {
				continue
			}
			if !ipInTrustedProxies(candidate, trustedProxies) {
				return candidate.String()
			}
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if ip := net.ParseIP(xri); ip != nil {
			return ip.String()
		}
	}
	return remoteIP.String()
}

func ipInTrustedProxies(ip net.IP, trusted []*net.IPNet) bool {
	for _, cidr := range trusted {
		if cidr.Contains(ip) {
			return true
		}
	}
	return false
}
