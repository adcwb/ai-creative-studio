package agentic

import (
	"strings"
	"time"
)

type VisibilityScope string

const (
	VisibilityCompany VisibilityScope = "company"
	VisibilityDept    VisibilityScope = "dept"
	VisibilityGroup   VisibilityScope = "group"
)

type MCPTransport string

const (
	MCPStreamableHTTP MCPTransport = "streamable_http"
	MCPSSE            MCPTransport = "sse"
	MCPStdio          MCPTransport = "stdio"
)

type RunStatus string

const (
	RunRunning     RunStatus = "running"
	RunInterrupted RunStatus = "interrupted"
	RunCompleted   RunStatus = "completed"
	RunRejected    RunStatus = "rejected"
	RunFailed      RunStatus = "failed"
)

type InterruptStatus string

const (
	InterruptPending  InterruptStatus = "pending"
	InterruptApproved InterruptStatus = "approved"
	InterruptRejected InterruptStatus = "rejected"
)

// SkillVersion represents an immutable published SKILL.md snapshot.
type SkillVersion struct {
	ID             string         `json:"id"`
	SkillID        string         `json:"skill_id"`
	Semver         string         `json:"semver"`
	SkillMarkdown  string         `json:"skill_markdown"`
	InputSchema    map[string]any `json:"input_schema_json"`
	BoundToolNames []string       `json:"bound_tool_names"`
	ExampleIO      map[string]any `json:"example_io_json,omitempty"`
	PublishedBy    string         `json:"published_by"`
	CreatedAt      time.Time      `json:"created_at"`
}

// Skill represents a managed enterprise agent skill entry.
type Skill struct {
	ID              string          `json:"id"`
	Slug            string          `json:"slug"`
	Name            string          `json:"name"`
	Category        string          `json:"category"`
	StudioDomain    string          `json:"studio_domain"`
	Description     string          `json:"description"`
	VisibilityScope VisibilityScope `json:"visibility_scope"`
	AllowedDeptIDs  []string        `json:"allowed_dept_ids"`
	AllowedGroupIDs []string        `json:"allowed_group_ids"`
	ActiveVersionID *string         `json:"active_version_id,omitempty"`
	ActiveVersion   *SkillVersion   `json:"active_version,omitempty"`
	Status          string          `json:"status"`
	CreatedBy       string          `json:"created_by"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

// ParsedSkillDoc holds validated frontmatter fields and Markdown body parsed from SKILL.md.
type ParsedSkillDoc struct {
	Name         string
	Slug         string
	Category     string
	StudioDomain string
	Description  string
	Tools        []string
	Body         string
}

// MCPToolDescriptor caches metadata discovered from an MCP server.
type MCPToolDescriptor struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema,omitempty"`
}

// MCPServer defines an enterprise MCP gateway endpoint & tool whitelist.
type MCPServer struct {
	ID              string              `json:"id"`
	ServerCode      string              `json:"server_code"`
	DisplayName     string              `json:"display_name"`
	Transport       MCPTransport        `json:"transport"`
	EndpointURL     string              `json:"endpoint_url,omitempty"`
	StdioCommand    string              `json:"stdio_command,omitempty"`
	StdioArgs       []string            `json:"stdio_args,omitempty"`
	HasAuthHeaders  bool                `json:"has_auth_headers"`
	TimeoutMS       int                 `json:"timeout_ms"`
	ToolAllowlist   []string            `json:"tool_allowlist"`
	AllowedRoles    []string            `json:"allowed_role_codes"`
	DiscoveredTools []MCPToolDescriptor `json:"discovered_tools_json"`
	Status          string              `json:"status"`
	LastProbeAt     *time.Time          `json:"last_probe_at,omitempty"`
	LastProbeState  string              `json:"last_probe_status"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
}

// TokenUsage records normalized token consumption emitted on Copilot completion events.
type TokenUsage struct {
	InputTokens  int `json:"input_tokens,omitempty"`
	OutputTokens int `json:"output_tokens,omitempty"`
	TotalTokens  int `json:"total_tokens,omitempty"`
}

// CopilotEvent represents one SSE event emitted by the Eino ADK runtime.
type CopilotEvent struct {
	Type         string             `json:"type"` // status | token | tool_call | tool_result | interrupt | done | error
	Timestamp    time.Time          `json:"timestamp"`
	Step         string             `json:"step,omitempty"`
	Text         string             `json:"text,omitempty"`
	ToolName     string             `json:"tool_name,omitempty"`
	ToolArgs     map[string]any     `json:"tool_args,omitempty"`
	ToolResult   map[string]any     `json:"tool_result,omitempty"`
	Interrupt    *InterruptProposal `json:"interrupt,omitempty"`
	Usage        *TokenUsage        `json:"usage,omitempty"`
	ErrorCode    string             `json:"error_code,omitempty"`
	ErrorMessage string             `json:"error_message,omitempty"`
}

// InterruptProposal describes a pending human-in-the-loop approval checkpoint.
type InterruptProposal struct {
	ID           string          `json:"id"`
	RunID        string          `json:"run_id"`
	CheckpointID string          `json:"checkpoint_id"`
	ToolName     string          `json:"tool_name"`
	Title        string          `json:"title"`
	Summary      string          `json:"summary"`
	Proposal     map[string]any  `json:"proposal_json"`
	Status       InterruptStatus `json:"status"`
	DecidedBy    string          `json:"decided_by,omitempty"`
	DecisionNote string          `json:"decision_note,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	DecidedAt    *time.Time      `json:"decided_at,omitempty"`
}

// CopilotImageAttachment stores one user-attached image on a Copilot turn.
type CopilotImageAttachment struct {
	URL      string `json:"url"`
	Name     string `json:"name,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
}

// ExtractCopilotImages reads persisted image attachments from CopilotRun.Inputs.
func ExtractCopilotImages(inputs map[string]any) []CopilotImageAttachment {
	if len(inputs) == 0 {
		return nil
	}
	raw, ok := inputs["images"]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []CopilotImageAttachment:
		out := make([]CopilotImageAttachment, 0, len(v))
		for _, item := range v {
			if u := strings.TrimSpace(item.URL); u != "" {
				item.URL = u
				item.Name = strings.TrimSpace(item.Name)
				item.MimeType = strings.TrimSpace(item.MimeType)
				out = append(out, item)
			}
		}
		return out
	case []any:
		out := make([]CopilotImageAttachment, 0, len(v))
		for _, entry := range v {
			switch m := entry.(type) {
			case map[string]any:
				u, _ := m["url"].(string)
				u = strings.TrimSpace(u)
				if u == "" {
					continue
				}
				name, _ := m["name"].(string)
				mimeType, _ := m["mime_type"].(string)
				out = append(out, CopilotImageAttachment{
					URL:      u,
					Name:     strings.TrimSpace(name),
					MimeType: strings.TrimSpace(mimeType),
				})
			case CopilotImageAttachment:
				if u := strings.TrimSpace(m.URL); u != "" {
					m.URL = u
					out = append(out, m)
				}
			}
		}
		return out
	default:
		return nil
	}
}

// CopilotThread groups multi-turn AI Director runs into a persistent conversation.
type CopilotThread struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	DeptID      string    `json:"dept_id"`
	WorkspaceID string    `json:"workspace_id"`
	Title       string    `json:"title"`
	SkillSlug   string    `json:"skill_slug,omitempty"`
	RunCount    int       `json:"run_count"`
	LastPrompt  string    `json:"last_prompt,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CopilotRun records one full execution trace of the Right AI Copilot.
type CopilotRun struct {
	ID               string             `json:"id"`
	ThreadID         string             `json:"thread_id,omitempty"`
	UserID           string             `json:"user_id"`
	DeptID           string             `json:"dept_id"`
	WorkspaceID      string             `json:"workspace_id"`
	StudioDomain     string             `json:"studio_domain"`
	SkillSlug        string             `json:"skill_slug,omitempty"`
	Prompt           string             `json:"prompt"`
	Inputs           map[string]any     `json:"inputs_json"`
	Status           RunStatus          `json:"status"`
	Events           []CopilotEvent     `json:"events_json"`
	OutputText       string             `json:"output_text"`
	ErrorCode        string             `json:"error_code,omitempty"`
	PendingInterrupt *InterruptProposal `json:"pending_interrupt,omitempty"`
	CreatedAt        time.Time          `json:"created_at"`
	UpdatedAt        time.Time          `json:"updated_at"`
}
