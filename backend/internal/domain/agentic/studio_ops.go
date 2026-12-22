package agentic

import (
	"strings"
	"time"
)

// CopywritingDraft represents a persisted copywriting studio draft.
type CopywritingDraft struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspace_id"`
	OwnerUserID   string    `json:"owner_user_id"`
	Template      string    `json:"template"`
	Topic         string    `json:"topic"`
	Audience      string    `json:"audience"`
	TargetLength  int       `json:"target_length"`
	ReferenceText string    `json:"reference_text"`
	OutputText    string    `json:"output_text"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ComplianceIssue flags an advertising-law or brand-safety risk term inside copy text.
type ComplianceIssue struct {
	Term       string `json:"term"`
	Severity   string `json:"severity"` // error | warning
	Category   string `json:"category"`
	Suggestion string `json:"suggestion"`
	Position   int    `json:"position"`
}

type complianceRule struct {
	term       string
	severity   string
	category   string
	suggestion string
}

var adLawRules = []complianceRule{
	{term: "国家级", severity: "error", category: "绝对化用语", suggestion: "删除或改为有官方证明的客观描述"},
	{term: "世界级", severity: "error", category: "绝对化用语", suggestion: "改为“面向全球市场”或具体数据"},
	{term: "最高级", severity: "error", category: "绝对化用语", suggestion: "改为“高标准”或“旗舰级”"},
	{term: "最佳", severity: "error", category: "绝对化用语", suggestion: "改为“优选”或“高口碑”"},
	{term: "最好", severity: "error", category: "绝对化用语", suggestion: "改为“更适合”或引用评测结论"},
	{term: "第一", severity: "warning", category: "排位声明", suggestion: "如非权威榜单第一请加注来源或改为“领先”"},
	{term: "唯一", severity: "warning", category: "排位声明", suggestion: "核实是否具备排他性依据，否则改为“特色”"},
	{term: "绝对", severity: "error", category: "绝对化用语", suggestion: "改为“高度”或“显著”"},
	{term: "顶级", severity: "warning", category: "绝对化用语", suggestion: "改为“高端”或“专业级”"},
	{term: "极品", severity: "error", category: "绝对化用语", suggestion: "改为“精选”或“匠心”"},
	{term: "全网最低", severity: "error", category: "价格承诺", suggestion: "改为“限时特惠”或标注具体活动价"},
	{term: "史上最低", severity: "error", category: "价格承诺", suggestion: "删除绝对化价格表述，改为具体折扣"},
	{term: "100%", severity: "warning", category: "量化保证", suggestion: "提供第三方检测数据或改为“显著提升”"},
	{term: "根治", severity: "error", category: "功效承诺", suggestion: "严禁医疗功效断言，改为“辅助改善”"},
	{term: "包治", severity: "error", category: "功效承诺", suggestion: "删除医疗治愈类承诺"},
	{term: "永久有效", severity: "warning", category: "效果承诺", suggestion: "明确具体质保/有效期限"},
	{term: "零风险", severity: "error", category: "金融/安全承诺", suggestion: "补充风险提示，避免保证无风险"},
	{term: "稳赚不赔", severity: "error", category: "金融承诺", suggestion: "严禁收益保底宣传"},
}

// CheckCopywritingCompliance inspects text against common Chinese advertising-law risk terms.
func CheckCopywritingCompliance(text string) []ComplianceIssue {
	issues := []ComplianceIssue{}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return issues
	}
	for _, rule := range adLawRules {
		offset := 0
		for {
			idx := strings.Index(trimmed[offset:], rule.term)
			if idx < 0 {
				break
			}
			pos := offset + idx
			issues = append(issues, ComplianceIssue{
				Term:       rule.term,
				Severity:   rule.severity,
				Category:   rule.category,
				Suggestion: rule.suggestion,
				Position:   len([]rune(trimmed[:pos])),
			})
			offset = pos + len(rule.term)
		}
	}
	return issues
}

// CreativeTemplate is a persisted reusable prompt template for Workflows / Image generation.
type CreativeTemplate struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspace_id"`
	OwnerUserID    string    `json:"owner_user_id"`
	Category       string    `json:"category"`
	Title          string    `json:"title"`
	Prompt         string    `json:"prompt"`
	AspectRatio    string    `json:"aspect_ratio"`
	NegativePrompt string    `json:"negative_prompt"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// WorkflowStepState captures durable per-step execution status inside a workflow run.
type WorkflowStepState struct {
	Key          string `json:"key"`
	Label        string `json:"label"`
	Enabled      bool   `json:"enabled"`
	Status       string `json:"status"` // pending | skipped | running | succeeded | failed
	Output       string `json:"output,omitempty"`
	MediaURL     string `json:"media_url,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
}

// WorkflowRun represents a durable server-side automated creative pipeline execution.
type WorkflowRun struct {
	ID           string              `json:"id"`
	WorkspaceID  string              `json:"workspace_id"`
	OwnerUserID  string              `json:"owner_user_id"`
	Title        string              `json:"title"`
	Brief        string              `json:"brief"`
	AspectRatio  string              `json:"aspect_ratio"`
	Steps        []WorkflowStepState `json:"steps"`
	Status       string              `json:"status"` // queued | running | succeeded | failed
	ErrorMessage string              `json:"error_message,omitempty"`
	Result       map[string]any      `json:"result,omitempty"`
	CreatedAt    time.Time           `json:"created_at"`
	UpdatedAt    time.Time           `json:"updated_at"`
	CompletedAt  *time.Time          `json:"completed_at,omitempty"`
}

// AgentProfile is an administrator-editable AI agent persona binding skills, MCP servers, and a model slot.
type AgentProfile struct {
	ID              string    `json:"id"`
	Slug            string    `json:"slug"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	StudioDomain    string    `json:"studio_domain"`
	SlotCode        string    `json:"slot_code"`
	SystemPrompt    string    `json:"system_prompt"`
	Temperature     float64   `json:"temperature"`
	MaxIterations   int       `json:"max_iterations"`
	BoundSkillSlugs []string  `json:"bound_skill_slugs"`
	BoundMCPCodes   []string  `json:"bound_mcp_codes"`
	Status          string    `json:"status"` // active | disabled
	CreatedBy       string    `json:"created_by"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}
