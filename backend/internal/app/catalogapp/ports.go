package catalogapp

import (
	"context"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

// ProviderRecord includes encrypted credential storage details inside infra/store layers.
type ProviderRecord struct {
	catalog.Provider
	EncryptedCredential string
}

// CreateProviderInput defines fields required to create or register an AI provider.
type CreateProviderInput struct {
	ProviderCode   string           `json:"provider_code"`
	DisplayName    string           `json:"display_name"`
	Protocol       catalog.Protocol `json:"protocol"`
	BaseURL        string           `json:"base_url"`
	APIKey         string           `json:"api_key,omitempty"`
	MaxConcurrency int              `json:"max_concurrency"`
	TimeoutMS      int              `json:"timeout_ms"`
}

// UpdateProviderInput defines partial updates for an existing provider.
type UpdateProviderInput struct {
	DisplayName    *string           `json:"display_name,omitempty"`
	Protocol       *catalog.Protocol `json:"protocol,omitempty"`
	BaseURL        *string           `json:"base_url,omitempty"`
	APIKey         *string           `json:"api_key,omitempty"`
	MaxConcurrency *int              `json:"max_concurrency,omitempty"`
	TimeoutMS      *int              `json:"timeout_ms,omitempty"`
	Status         *string           `json:"status,omitempty"`
}

// CreateComputeNodeInput registers an internal GPU compute node.
type CreateComputeNodeInput struct {
	NodeCode         string           `json:"node_code"`
	DisplayName      string           `json:"display_name"`
	NodeType         catalog.NodeType `json:"node_type"`
	EndpointURL      string           `json:"endpoint_url"`
	WebRTCURL        string           `json:"webrtc_url,omitempty"`
	GPUInfo          map[string]any   `json:"gpu_info_json,omitempty"`
	SupportedEngines []string         `json:"supported_engines"`
	MaxSlots         int              `json:"max_slots"`
}

// UpdateComputeNodeInput updates GPU compute node configuration or drain state.
type UpdateComputeNodeInput struct {
	DisplayName      *string             `json:"display_name,omitempty"`
	EndpointURL      *string             `json:"endpoint_url,omitempty"`
	WebRTCURL        *string             `json:"webrtc_url,omitempty"`
	SupportedEngines *[]string           `json:"supported_engines,omitempty"`
	MaxSlots         *int                `json:"max_slots,omitempty"`
	Status           *catalog.NodeStatus `json:"status,omitempty"`
}

// HeartbeatInput updates live compute node health & active leases.
type HeartbeatInput struct {
	GPUInfo      map[string]any `json:"gpu_info_json,omitempty"`
	ActiveLeases *int           `json:"active_leases,omitempty"`
	Status       string         `json:"status,omitempty"`
}

// CreateModelInput creates a Layer 2 AI model entry.
type CreateModelInput struct {
	ProviderID  string `json:"provider_id"`
	ModelCode   string `json:"model_code"`
	DisplayName string `json:"display_name"`
	BrandIcon   string `json:"brand_icon,omitempty"`
}

// UpdateModelInput modifies Layer 2 AI model metadata.
type UpdateModelInput struct {
	DisplayName *string `json:"display_name,omitempty"`
	BrandIcon   *string `json:"brand_icon,omitempty"`
	Status      *string `json:"status,omitempty"`
}

// UpsertCapabilityInput creates or updates one capability spec on a model.
type UpsertCapabilityInput struct {
	Modality catalog.Modality       `json:"modality"`
	Spec     catalog.CapabilitySpec `json:"capability_spec"`
	Enabled  *bool                  `json:"enabled,omitempty"`
}

// UpdateSlotBindingInput hot-binds primary/candidates/fallback capabilities to a semantic slot.
type UpdateSlotBindingInput struct {
	PrimaryCapabilityID    *string  `json:"primary_capability_id"`
	CandidateCapabilityIDs []string `json:"candidate_capability_ids"`
	FallbackCapabilityID   *string  `json:"fallback_capability_id"`
}

// SubmitTaskInput queues an async AI generation/inference task using semantic slot + pre-flight checks.
type SubmitTaskInput struct {
	IdempotencyKey string                    `json:"idempotency_key"`
	WorkspaceID    string                    `json:"workspace_id"`
	GroupID        *string                   `json:"group_id,omitempty"`
	SlotCode       string                    `json:"slot_code"`
	CapabilityID   *string                   `json:"capability_id,omitempty"`
	Priority       int                       `json:"priority,omitempty"`
	Params         catalog.TaskRequestParams `json:"params"`
}

// SubmitLocalTaskInput queues a local system execution task (e.g. editor.render_mp4) without a model slot binding.
type SubmitLocalTaskInput struct {
	IdempotencyKey string                    `json:"idempotency_key"`
	WorkspaceID    string                    `json:"workspace_id"`
	GroupID        *string                   `json:"group_id,omitempty"`
	Kind           string                    `json:"kind"`
	Priority       int                       `json:"priority,omitempty"`
	Params         catalog.TaskRequestParams `json:"params"`
}

// EnqueueTaskRecord carries validated DB fields for single-transaction idempotent task creation.
type EnqueueTaskRecord struct {
	ID             string
	IdempotencyKey string
	UserID         string
	DeptID         string
	GroupID        *string
	WorkspaceID    string
	SlotCode       string
	CapabilityID   string
	NodeID         *string
	Priority       int
	Payload        map[string]any
	MaxAttempts    int
}

// CompleteTaskInput commits terminal task state & usage ledger atomically under lease fencing.
type CompleteTaskInput struct {
	TaskID       string
	LeaseToken   string
	Succeeded    bool
	Result       map[string]any
	ErrorCode    string
	ErrorMessage string
	Usage        catalog.UsageRecord
}

// Store persists Layer 1-4 catalog entities, leases, and usage records.
type Store interface {
	ListProviders(ctx context.Context) ([]ProviderRecord, error)
	GetProvider(ctx context.Context, id string) (*ProviderRecord, error)
	CreateProvider(ctx context.Context, rec ProviderRecord) (*ProviderRecord, error)
	UpdateProvider(ctx context.Context, rec ProviderRecord) (*ProviderRecord, error)
	DeleteProvider(ctx context.Context, id string) error
	UpdateProviderProbe(ctx context.Context, id string, probedAt time.Time, status string) error

	ListComputeNodes(ctx context.Context) ([]catalog.ComputeNode, error)
	GetComputeNode(ctx context.Context, id string) (*catalog.ComputeNode, error)
	CreateComputeNode(ctx context.Context, node catalog.ComputeNode) (*catalog.ComputeNode, error)
	UpdateComputeNode(ctx context.Context, node catalog.ComputeNode) (*catalog.ComputeNode, error)
	RecordNodeHeartbeat(ctx context.Context, id string, gpuInfo map[string]any, activeLeases *int, status catalog.NodeStatus, now time.Time) (*catalog.ComputeNode, error)

	ListModels(ctx context.Context) ([]catalog.Model, error)
	GetModel(ctx context.Context, id string) (*catalog.Model, error)
	CreateModel(ctx context.Context, model catalog.Model) (*catalog.Model, error)
	UpdateModel(ctx context.Context, model catalog.Model) (*catalog.Model, error)
	UpsertCapability(ctx context.Context, cap catalog.ModelCapability) (*catalog.ModelCapability, error)
	GetCapability(ctx context.Context, capabilityID string) (*catalog.ModelCapability, error)

	ListSlotBindings(ctx context.Context) ([]catalog.SlotBinding, error)
	GetSlotBinding(ctx context.Context, slotCode string) (*catalog.SlotBinding, error)
	UpdateSlotBinding(ctx context.Context, binding catalog.SlotBinding) (*catalog.SlotBinding, error)

	EnqueueTask(ctx context.Context, rec EnqueueTaskRecord) (*catalog.Task, bool, error)
	GetTask(ctx context.Context, taskID string) (*catalog.Task, error)
	ListTasks(ctx context.Context, userIDFilter string, workspaceIDFilter string, statusFilter string, limit int) ([]catalog.Task, error)
	CancelTask(ctx context.Context, taskID, userID string, isAdmin bool) (*catalog.Task, error)
	RetryTask(ctx context.Context, taskID, userID string, isAdmin bool) (*catalog.Task, error)
	DeleteTask(ctx context.Context, taskID, userID string, isAdmin bool) (*catalog.Task, error)
	ClaimNextTask(ctx context.Context, leaseToken string, leaseTTL time.Duration, now time.Time) (*catalog.Task, error)
	RenewTaskLease(ctx context.Context, taskID, leaseToken string, leaseTTL time.Duration, now time.Time) error
	CompleteTask(ctx context.Context, input CompleteTaskInput, now time.Time) error
	ReclaimExpiredLeases(ctx context.Context, now time.Time) (int, error)

	ListUsageSummaries(ctx context.Context, deptIDFilter string) ([]catalog.UsageSummary, error)
}

// SecretCipher encrypts/decrypts provider credentials bound to AAD.
type SecretCipher interface {
	Encrypt(aad string, plaintext string) (string, error)
	Decrypt(aad string, ciphertext string) (string, error)
}

// ProviderProber performs read-only connectivity verification and model discovery for cloud/compat providers.
type ProviderProber interface {
	ProbeProvider(ctx context.Context, provider catalog.Provider, apiKey string) error
	DiscoverModels(ctx context.Context, provider catalog.Provider, apiKey string) ([]catalog.UpstreamModel, error)
}

// NodeProber queries live GPU worker health & metadata.
type NodeProber interface {
	ProbeNode(ctx context.Context, node catalog.ComputeNode) (map[string]any, error)
}

// IDGenerator creates unique opaque identifiers and lease tokens.
type IDGenerator interface {
	NewToken() (string, error)
}

// AuditWriter optionally records security governance events into iam_audit_logs.
type AuditWriter interface {
	WriteAuditLog(ctx context.Context, entry iam.AuditLogEntry) error
}

// WorkspaceAccessChecker verifies whether an actor can access a given workspace.
type WorkspaceAccessChecker interface {
	CanAccessWorkspace(ctx context.Context, actor iam.SubjectContext, workspaceID string) (bool, error)
}
