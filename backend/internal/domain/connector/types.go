// Package connector defines pure domain contracts, normalization helpers, and
// diagnostic errors for extensible external platform CLI connectors.
package connector

import (
	"fmt"
	"strings"
	"time"
)

type Error struct {
	HTTPStatus int
	Code       string
	Message    string
	Field      string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("connector error: %s", e.Code)
}

func (e *Error) DiagnosticCode() string {
	if e == nil {
		return ""
	}
	return e.Code
}

func NewError(status int, code, message string) *Error {
	return &Error{HTTPStatus: status, Code: code, Message: message}
}

func NewFieldError(status int, code, message, field string) *Error {
	return &Error{HTTPStatus: status, Code: code, Message: message, Field: field}
}

type Meta struct {
	Code           string   `json:"code"`
	Name           string   `json:"name"`
	Vendor         string   `json:"vendor"`
	Category       string   `json:"category"`
	Description    string   `json:"description"`
	AuthMode       string   `json:"auth_mode"`
	InstallMethod  string   `json:"install_method"`
	DocsURL        string   `json:"docs_url,omitempty"`
	Capabilities   []string `json:"capabilities"`
	ResourceKinds  []string `json:"resource_kinds"`
	SkillSlug      string   `json:"skill_slug,omitempty"`
	EnvOverrideKey string   `json:"env_override_key,omitempty"`
}

type ConfigState struct {
	Code             string    `json:"code"`
	Enabled          bool      `json:"enabled"`
	BinaryOverride   string    `json:"binary_override,omitempty"`
	Notes            string    `json:"notes,omitempty"`
	OAuthAppID       string    `json:"oauth_app_id,omitempty"`
	OAuthAppSecret   string    `json:"oauth_app_secret,omitempty"`
	OAuthRedirectURI string    `json:"oauth_redirect_uri,omitempty"`
	UpdatedAt        time.Time `json:"updated_at,omitempty"`
}

type UpdateConfigInput struct {
	Enabled          *bool   `json:"enabled,omitempty"`
	BinaryOverride   *string `json:"binary_override,omitempty"`
	Notes            *string `json:"notes,omitempty"`
	OAuthAppID       *string `json:"oauth_app_id,omitempty"`
	OAuthAppSecret   *string `json:"oauth_app_secret,omitempty"`
	OAuthRedirectURI *string `json:"oauth_redirect_uri,omitempty"`
}

type StatusReport struct {
	Meta
	Enabled           bool       `json:"enabled"`
	BinaryOverride    string     `json:"binary_override,omitempty"`
	Installed         bool       `json:"installed"`
	BinaryPath        string     `json:"binary_path,omitempty"`
	Version           string     `json:"version,omitempty"`
	LatestVersion     string     `json:"latest_version,omitempty"`
	UpdateAvailable   bool       `json:"update_available"`
	LoggedIn          bool       `json:"logged_in"`
	CredentialStatus  string     `json:"credential_status,omitempty"`
	AccountLabel      string     `json:"account_label,omitempty"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
	SkillInstalled    bool       `json:"skill_installed"`
	SkillPath         string     `json:"skill_path,omitempty"`
	AuthIsolationMode string     `json:"auth_isolation_mode"`
	WritePublishReady bool       `json:"write_publish_ready"`
	OAuthConfigured   bool       `json:"oauth_configured"`
	OAuthAppID        string     `json:"oauth_app_id,omitempty"`
	OAuthRedirectURI  string     `json:"oauth_redirect_uri,omitempty"`
	PrereqHint        string     `json:"prereq_hint,omitempty"`
	Message           string     `json:"message,omitempty"`
}

type AuthBeginInput struct {
	Force          bool   `json:"force,omitempty"`
	AppID          string `json:"app_id,omitempty"`
	AppSecret      string `json:"app_secret,omitempty"`
	Cookie         string `json:"cookie,omitempty"`
	Tenant         string `json:"tenant,omitempty"`
	RedirectOrigin string `json:"-"`
}

type OAuthCallbackResult struct {
	Code         string `json:"code"`
	AccountLabel string `json:"account_label,omitempty"`
	Message      string `json:"message,omitempty"`
}

type AuthBeginResult struct {
	Status       string     `json:"status"`
	QRDataURI    string     `json:"qr_data_uri,omitempty"`
	AuthURL      string     `json:"auth_url,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	AccountLabel string     `json:"account_label,omitempty"`
	Instructions string     `json:"instructions,omitempty"`
	GuideURL     string     `json:"guide_url,omitempty"`
}

type AuthCompleteResult struct {
	Status            string     `json:"status"`
	LoggedIn          bool       `json:"logged_in"`
	AccountLabel      string     `json:"account_label,omitempty"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
	RetryAfterSeconds int        `json:"retry_after_seconds,omitempty"`
	Message           string     `json:"message,omitempty"`
}

type ResourceQuery struct {
	Kind   string `json:"kind,omitempty"`
	Query  string `json:"query,omitempty"`
	Count  int    `json:"count,omitempty"`
	Cursor string `json:"cursor,omitempty"`
}

type ResourceItem struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Title     string         `json:"title"`
	Summary   string         `json:"summary,omitempty"`
	CoverURL  string         `json:"cover_url,omitempty"`
	SourceURL string         `json:"source_url,omitempty"`
	Author    string         `json:"author,omitempty"`
	UpdatedAt string         `json:"updated_at,omitempty"`
	Text      string         `json:"text,omitempty"`
	ImageURLs []string       `json:"image_urls,omitempty"`
	Metrics   map[string]int `json:"metrics,omitempty"`
	MediaType string         `json:"media_type,omitempty"`
}

type ResourceListResult struct {
	Items      []ResourceItem `json:"items"`
	NextCursor string         `json:"next_cursor,omitempty"`
	HasMore    bool           `json:"has_more"`
	Message    string         `json:"message,omitempty"`
}

type ResourceContent struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind,omitempty"`
	Title     string   `json:"title,omitempty"`
	Text      string   `json:"text"`
	SourceURL string   `json:"source_url,omitempty"`
	ImageURLs []string `json:"image_urls,omitempty"`
	Author    string   `json:"author,omitempty"`
	UpdatedAt string   `json:"updated_at,omitempty"`
}

type PublishPrepInput struct {
	ProjectID   string   `json:"project_id,omitempty"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Hashtags    []string `json:"hashtags,omitempty"`
	Width       int      `json:"width,omitempty"`
	Height      int      `json:"height,omitempty"`
	DurationSec float64  `json:"duration_sec,omitempty"`
	MediaURL    string   `json:"media_url,omitempty"`
}

type PublishPrepPlan struct {
	Title             string   `json:"title"`
	FormattedCaption  string   `json:"formatted_caption"`
	AspectRatio       string   `json:"aspect_ratio"`
	SpecCompatible    bool     `json:"spec_compatible"`
	Warnings          []string `json:"warnings"`
	CLICapabilityMode string   `json:"cli_capability_mode"`
	RecommendedFlow   []string `json:"recommended_flow"`
	JianyingReady     bool     `json:"jianying_ready"`
	DryRunCommand     string   `json:"dry_run_command,omitempty"`
}

func SanitizeCode(code string) (string, error) {
	c := strings.ToLower(strings.TrimSpace(code))
	if c == "" || len(c) > 48 {
		return "", NewFieldError(400, "invalid_input", "请提供有效的连接器编码", "code")
	}
	for _, r := range c {
		isLower := r >= 'a' && r <= 'z'
		isDigit := r >= '0' && r <= '9'
		if !isLower && !isDigit && r != '_' && r != '-' {
			return "", NewFieldError(400, "invalid_input", "连接器编码仅支持小写字母、数字、中划线或下划线", "code")
		}
	}
	return c, nil
}

func SanitizeUserSegment(userID string) string {
	trimmed := strings.TrimSpace(userID)
	if trimmed == "" {
		return "anonymous"
	}
	var b strings.Builder
	b.Grow(len(trimmed))
	for _, r := range trimmed {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}

func NormalizeCount(count int) int {
	if count <= 0 {
		return 10
	}
	if count > 30 {
		return 30
	}
	return count
}
