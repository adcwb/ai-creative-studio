package agentapp

import (
	"context"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

// MCPServerRecord binds decrypted/encrypted header persistence inside infra.
type MCPServerRecord struct {
	agentic.MCPServer
	EncryptedAuthHeaders string
}

type CreateSkillInput struct {
	Slug            string                  `json:"slug"`
	Name            string                  `json:"name"`
	Category        string                  `json:"category,omitempty"`
	StudioDomain    string                  `json:"studio_domain,omitempty"`
	Description     string                  `json:"description"`
	VisibilityScope agentic.VisibilityScope `json:"visibility_scope,omitempty"`
	AllowedDeptIDs  []string                `json:"allowed_dept_ids,omitempty"`
	AllowedGroupIDs []string                `json:"allowed_group_ids,omitempty"`
	Semver          string                  `json:"semver,omitempty"`
	SkillMarkdown   string                  `json:"skill_markdown"`
	InputSchema     map[string]any          `json:"input_schema_json,omitempty"`
	ExampleIO       map[string]any          `json:"example_io_json,omitempty"`
}

type PublishSkillVersionInput struct {
	Semver         string         `json:"semver"`
	SkillMarkdown  string         `json:"skill_markdown"`
	InputSchema    map[string]any `json:"input_schema_json,omitempty"`
	BoundToolNames []string       `json:"bound_tool_names,omitempty"`
	ExampleIO      map[string]any `json:"example_io_json,omitempty"`
}

type CreateMCPServerInput struct {
	ServerCode    string               `json:"server_code"`
	DisplayName   string               `json:"display_name"`
	Transport     agentic.MCPTransport `json:"transport"`
	EndpointURL   string               `json:"endpoint_url,omitempty"`
	StdioCommand  string               `json:"stdio_command,omitempty"`
	StdioArgs     []string             `json:"stdio_args,omitempty"`
	AuthHeaders   map[string]string    `json:"auth_headers,omitempty"`
	TimeoutMS     int                  `json:"timeout_ms,omitempty"`
	ToolAllowlist []string             `json:"tool_allowlist,omitempty"`
	AllowedRoles  []string             `json:"allowed_role_codes,omitempty"`
}

type UpdateMCPServerInput struct {
	DisplayName   *string               `json:"display_name,omitempty"`
	Transport     *agentic.MCPTransport `json:"transport,omitempty"`
	EndpointURL   *string               `json:"endpoint_url,omitempty"`
	StdioCommand  *string               `json:"stdio_command,omitempty"`
	StdioArgs     *[]string             `json:"stdio_args,omitempty"`
	AuthHeaders   map[string]string     `json:"auth_headers,omitempty"`
	TimeoutMS     *int                  `json:"timeout_ms,omitempty"`
	ToolAllowlist *[]string             `json:"tool_allowlist,omitempty"`
	AllowedRoles  *[]string             `json:"allowed_role_codes,omitempty"`
	Status        *string               `json:"status,omitempty"`
}

type StartCopilotRunInput struct {
	WorkspaceID   string                           `json:"workspace_id"`
	ThreadID      string                           `json:"thread_id,omitempty"`
	StudioDomain  string                           `json:"studio_domain,omitempty"`
	SkillSlug     string                           `json:"skill_slug,omitempty"`
	Prompt        string                           `json:"prompt"`
	Inputs        map[string]any                   `json:"inputs_json,omitempty"`
	Images        []agentic.CopilotImageAttachment `json:"images,omitempty"`
	HistoryRunIDs []string                         `json:"history_run_ids,omitempty"`
	RoleCodes     []string                         `json:"-"`
}

type ResumeCopilotRunInput struct {
	CheckpointID string `json:"checkpoint_id"`
	Note         string `json:"note,omitempty"`
}

// RunExecutionSpec packages sanitized skills, MCP connections, and user prompt for the Eino runtime.
type RunExecutionSpec struct {
	Run            agentic.CopilotRun
	History        []agentic.CopilotRun
	Actor          iam.SubjectContext
	Skill          *agentic.Skill
	SkillMarkdown  string
	AllowedMCPs    []ResolvedMCPServer
	RoleCodes      []string
	IsSuperAdmin   bool
	ForceWriteTool bool
}

// AuditWriter optionally records security governance events into iam_audit_logs.
type AuditWriter interface {
	WriteAuditLog(ctx context.Context, entry iam.AuditLogEntry) error
}

// ResolvedMCPServer carries decrypted headers strictly into einort/mcpgw in-memory runtime.
type ResolvedMCPServer struct {
	Server      agentic.MCPServer
	AuthHeaders map[string]string
}

// RunOutcome summarizes an Eino runtime execution pass (either interrupted or terminal).
type RunOutcome struct {
	Status     agentic.RunStatus
	OutputText string
	Interrupt  *agentic.InterruptProposal
	Usage      *agentic.TokenUsage
	ErrorCode  string
}

type Store interface {
	ListSkills(ctx context.Context) ([]agentic.Skill, error)
	GetSkill(ctx context.Context, id string) (*agentic.Skill, error)
	GetSkillBySlug(ctx context.Context, slug string) (*agentic.Skill, error)
	CreateSkillWithVersion(ctx context.Context, skill agentic.Skill, version agentic.SkillVersion) (*agentic.Skill, error)
	PublishSkillVersion(ctx context.Context, version agentic.SkillVersion) (*agentic.Skill, error)
	ListSkillVersions(ctx context.Context, skillID string) ([]agentic.SkillVersion, error)

	ListMCPServers(ctx context.Context) ([]MCPServerRecord, error)
	GetMCPServer(ctx context.Context, id string) (*MCPServerRecord, error)
	CreateMCPServer(ctx context.Context, rec MCPServerRecord) (*MCPServerRecord, error)
	UpdateMCPServer(ctx context.Context, rec MCPServerRecord) (*MCPServerRecord, error)
	DeleteMCPServer(ctx context.Context, id string) error
	UpdateMCPProbe(ctx context.Context, id string, probedAt time.Time, status string, tools []agentic.MCPToolDescriptor) error

	CreateCopilotRun(ctx context.Context, run agentic.CopilotRun) (*agentic.CopilotRun, error)
	GetCopilotRun(ctx context.Context, id string) (*agentic.CopilotRun, error)
	ListCopilotRuns(ctx context.Context, userID string, limit int) ([]agentic.CopilotRun, error)
	UpdateCopilotRunState(ctx context.Context, runID string, status agentic.RunStatus, events []agentic.CopilotEvent, outputText, errCode string, updatedAt time.Time) error
	CreateInterrupt(ctx context.Context, prop agentic.InterruptProposal) error
	GetInterruptByCheckpoint(ctx context.Context, runID, checkpointID string) (*agentic.InterruptProposal, error)
	DecideInterrupt(ctx context.Context, interruptID string, nextStatus agentic.InterruptStatus, actorUserID, note string, decidedAt time.Time) error
}

// ThreadStore persists multi-turn AI Director conversation threads.
type ThreadStore interface {
	CreateCopilotThread(ctx context.Context, thread agentic.CopilotThread) (*agentic.CopilotThread, error)
	GetCopilotThread(ctx context.Context, id string) (*agentic.CopilotThread, error)
	ListCopilotThreads(ctx context.Context, userID, workspaceID string, limit int) ([]agentic.CopilotThread, error)
	UpdateCopilotThread(ctx context.Context, id, title, skillSlug string, updatedAt time.Time) (*agentic.CopilotThread, error)
	DeleteCopilotThread(ctx context.Context, id string) error
	ListCopilotRunsByThread(ctx context.Context, threadID string, limit int) ([]agentic.CopilotRun, error)
}

type SecretCipher interface {
	Encrypt(aad string, plaintext string) (string, error)
	Decrypt(aad string, ciphertext string) (string, error)
}

type MCPProber interface {
	ProbeAndDiscover(ctx context.Context, server agentic.MCPServer, authHeaders map[string]string) ([]agentic.MCPToolDescriptor, error)
}

type CopilotRuntime interface {
	Execute(ctx context.Context, spec RunExecutionSpec, emit func(agentic.CopilotEvent) error) (RunOutcome, error)
	Resume(ctx context.Context, spec RunExecutionSpec, proposal agentic.InterruptProposal, note string, emit func(agentic.CopilotEvent) error) (RunOutcome, error)
}

type IDGenerator interface {
	NewToken() (string, error)
}
