package catalog

import "time"

type Protocol string

const (
	ProtocolOpenAIChat        Protocol = "openai_chat"
	ProtocolAnthropicMessages Protocol = "anthropic_messages"
	ProtocolGeminiNative      Protocol = "gemini_native"
	ProtocolArkVisual         Protocol = "ark_visual"
	ProtocolMinimaxVideo      Protocol = "minimax_video"
	ProtocolKlingVideo        Protocol = "kling_video"
	ProtocolComfyUIHTTP       Protocol = "comfyui_http"
	ProtocolAutoDLComfyUI     Protocol = "autodl_comfyui"
)

type Modality string

const (
	ModalityTextChat        Modality = "text_chat"
	ModalityImageGeneration Modality = "image_generation"
	ModalityImageInpaint    Modality = "image_inpaint"
	ModalityImageCutout     Modality = "image_cutout"
	ModalityVideoGeneration Modality = "video_generation"
	ModalityAudioTTS        Modality = "audio_tts"
	ModalityAudioASR        Modality = "audio_asr"
	ModalityAvatarLipsync   Modality = "avatar_lipsync"
	ModalityAvatarRTC       Modality = "avatar_rtc"
)

type NodeType string

const (
	NodeTypeComfyUI      NodeType = "comfyui"
	NodeTypeVoiceWorker  NodeType = "voice_worker"
	NodeTypeAvatarWorker NodeType = "avatar_worker"
)

type NodeStatus string

const (
	NodeStatusOnline   NodeStatus = "online"
	NodeStatusDraining NodeStatus = "draining"
	NodeStatusOffline  NodeStatus = "offline"
)

type TaskStatus string

const (
	TaskQueued    TaskStatus = "queued"
	TaskLeased    TaskStatus = "leased"
	TaskRunning   TaskStatus = "running"
	TaskSucceeded TaskStatus = "succeeded"
	TaskFailed    TaskStatus = "failed"
	TaskCancelled TaskStatus = "cancelled"
)

// Provider represents Layer 1 cloud or internal API provider connection config.
type Provider struct {
	ID             string     `json:"id"`
	ProviderCode   string     `json:"provider_code"`
	DisplayName    string     `json:"display_name"`
	Protocol       Protocol   `json:"protocol"`
	BaseURL        string     `json:"base_url"`
	HasCredential  bool       `json:"has_credential"`
	MaxConcurrency int        `json:"max_concurrency"`
	TimeoutMS      int        `json:"timeout_ms"`
	Status         string     `json:"status"`
	LastProbeAt    *time.Time `json:"last_probe_at,omitempty"`
	LastProbeState string     `json:"last_probe_status"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// UpstreamModel describes a model dynamically discovered from an upstream provider API.
type UpstreamModel struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name,omitempty"`
	OwnedBy     string `json:"owned_by,omitempty"`
}

// ComputeNode represents Layer 1 internal GPU node (ComfyUI / Voice / Avatar).
type ComputeNode struct {
	ID               string         `json:"id"`
	NodeCode         string         `json:"node_code"`
	DisplayName      string         `json:"display_name"`
	NodeType         NodeType       `json:"node_type"`
	EndpointURL      string         `json:"endpoint_url"`
	WebRTCURL        string         `json:"webrtc_url,omitempty"`
	GPUInfo          map[string]any `json:"gpu_info_json"`
	SupportedEngines []string       `json:"supported_engines"`
	MaxSlots         int            `json:"max_slots"`
	ActiveLeases     int            `json:"active_leases"`
	LastHeartbeatAt  *time.Time     `json:"last_heartbeat_at,omitempty"`
	Status           NodeStatus     `json:"status"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
}

// Model represents Layer 2 provider-backed AI model metadata.
type Model struct {
	ID           string            `json:"id"`
	ProviderID   string            `json:"provider_id"`
	ModelCode    string            `json:"model_code"`
	DisplayName  string            `json:"display_name"`
	BrandIcon    string            `json:"brand_icon,omitempty"`
	Status       string            `json:"status"`
	Capabilities []ModelCapability `json:"capabilities"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// CapabilitySpec defines strict JSON-schema-validated physical limits for a model modality.
type CapabilitySpec struct {
	Modality                 Modality `json:"modality"`
	AspectRatios             []string `json:"aspectRatios,omitempty"`
	Resolutions              []string `json:"resolutions,omitempty"`
	Durations                []int    `json:"durations,omitempty"`
	MaxReferenceImages       int      `json:"maxReferenceImages,omitempty"`
	SupportsInpaintMask      bool     `json:"supportsInpaintMask,omitempty"`
	SupportsFirstLastFrame   bool     `json:"supportsFirstLastFrame,omitempty"`
	SupportsMultiSubjectRef  bool     `json:"supportsMultiSubjectRef,omitempty"`
	SupportsAudioDrivenVideo bool     `json:"supportsAudioDrivenVideo,omitempty"`
	SupportsNativeVideoAudio bool     `json:"supportsNativeVideoAudio,omitempty"`
	SupportsNegativePrompt   bool     `json:"supportsNegativePrompt,omitempty"`
	SupportsStreaming        bool     `json:"supportsStreaming,omitempty"`
	SupportsToolCalling      bool     `json:"supportsToolCalling,omitempty"`
	MaxPromptChars           int      `json:"maxPromptChars,omitempty"`
	BrandIcon                string   `json:"brandIcon,omitempty"`
	RequiredEngine           string   `json:"requiredEngine,omitempty"`
}

// ModelCapability represents one concrete modality entry under an AI model.
type ModelCapability struct {
	ID        string         `json:"id"`
	ModelID   string         `json:"model_id"`
	Modality  Modality       `json:"modality"`
	Spec      CapabilitySpec `json:"capability_spec"`
	Enabled   bool           `json:"enabled"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// SlotBinding represents Layer 3 semantic business slot routing configuration.
type SlotBinding struct {
	SlotCode               string    `json:"slot_code"`
	DisplayName            string    `json:"display_name"`
	Modality               Modality  `json:"modality"`
	PrimaryCapabilityID    *string   `json:"primary_capability_id,omitempty"`
	CandidateCapabilityIDs []string  `json:"candidate_capability_ids"`
	FallbackCapabilityID   *string   `json:"fallback_capability_id,omitempty"`
	UpdatedBy              string    `json:"updated_by,omitempty"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// TaskRequestParams carries user-supplied generation parameters validated pre-flight against CapabilitySpec.
type TaskRequestParams struct {
	Prompt                 string         `json:"prompt,omitempty"`
	AspectRatio            string         `json:"aspect_ratio,omitempty"`
	Resolution             string         `json:"resolution,omitempty"`
	DurationSeconds        int            `json:"duration_seconds,omitempty"`
	ReferenceImageCount    int            `json:"reference_image_count,omitempty"`
	RequiresInpaintMask    bool           `json:"requires_inpaint_mask,omitempty"`
	RequiresFirstLastFrame bool           `json:"requires_first_last_frame,omitempty"`
	Extra                  map[string]any `json:"extra,omitempty"`
}

// Task represents Layer 4 single-tx PostgreSQL leased async work item.
type Task struct {
	ID             string         `json:"id"`
	IdempotencyKey string         `json:"idempotency_key"`
	UserID         string         `json:"user_id"`
	DeptID         string         `json:"dept_id"`
	GroupID        *string        `json:"group_id,omitempty"`
	WorkspaceID    string         `json:"workspace_id"`
	SlotCode       string         `json:"slot_code"`
	CapabilityID   *string        `json:"capability_id,omitempty"`
	NodeID         *string        `json:"node_id,omitempty"`
	Status         TaskStatus     `json:"status"`
	Priority       int            `json:"priority"`
	Payload        map[string]any `json:"payload_json"`
	Result         map[string]any `json:"result_json,omitempty"`
	ErrorCode      string         `json:"error_code,omitempty"`
	ErrorMessage   string         `json:"error_message,omitempty"`
	LeaseToken     string         `json:"lease_token,omitempty"`
	LeaseExpiresAt *time.Time     `json:"lease_expires_at,omitempty"`
	Attempt        int            `json:"attempt"`
	MaxAttempts    int            `json:"max_attempts"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	CompletedAt    *time.Time     `json:"completed_at,omitempty"`
}

// UsageRecord records Layer 4 enterprise compute consumption by dept/group/user/model (no paywall).
type UsageRecord struct {
	ID           string    `json:"id"`
	TaskID       *string   `json:"task_id,omitempty"`
	DeptID       string    `json:"dept_id"`
	GroupID      *string   `json:"group_id,omitempty"`
	UserID       string    `json:"user_id"`
	ModelID      string    `json:"model_id"`
	SlotCode     string    `json:"slot_code"`
	LatencyMS    int       `json:"latency_ms"`
	InputTokens  int       `json:"input_tokens"`
	OutputTokens int       `json:"output_tokens"`
	MediaSeconds float64   `json:"media_seconds"`
	CreatedAt    time.Time `json:"created_at"`
}

// UsageSummary aggregates enterprise usage metrics by department and slot.
type UsageSummary struct {
	DeptID       string  `json:"dept_id"`
	SlotCode     string  `json:"slot_code"`
	ModelID      string  `json:"model_id"`
	RequestCount int     `json:"request_count"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	MediaSeconds float64 `json:"media_seconds"`
	AvgLatencyMS int     `json:"avg_latency_ms"`
}
