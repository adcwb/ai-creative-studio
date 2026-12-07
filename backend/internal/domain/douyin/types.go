// Package douyin defines pure domain types, validation rules, and diagnostic errors
// for built-in douyin-open-cli orchestration using Go standard library only.
package douyin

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
	return fmt.Sprintf("douyin error: %s", e.Code)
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

type StatusReport struct {
	Installed         bool       `json:"installed"`
	BinaryPath        string     `json:"binary_path,omitempty"`
	Version           string     `json:"version,omitempty"`
	LatestVersion     string     `json:"latest_version,omitempty"`
	UpdateAvailable   bool       `json:"update_available"`
	LoggedIn          bool       `json:"logged_in"`
	CredentialStatus  string     `json:"credential_status,omitempty"`
	OpenID            string     `json:"open_id,omitempty"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
	SkillInstalled    bool       `json:"skill_installed"`
	SkillPath         string     `json:"skill_path,omitempty"`
	AuthIsolationMode string     `json:"auth_isolation_mode"`
	WritePublishReady bool       `json:"write_publish_ready"`
	Capabilities      []string   `json:"capabilities"`
	Message           string     `json:"message,omitempty"`
}

type AuthBeginResult struct {
	Status       string     `json:"status"`
	QRDataURI    string     `json:"qr_data_uri,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	OpenID       string     `json:"open_id,omitempty"`
	Instructions string     `json:"instructions,omitempty"`
	GuideURL     string     `json:"guide_url,omitempty"`
}

type AuthCompleteResult struct {
	Status            string     `json:"status"`
	LoggedIn          bool       `json:"logged_in"`
	OpenID            string     `json:"open_id,omitempty"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
	RetryAfterSeconds int        `json:"retry_after_seconds,omitempty"`
	Message           string     `json:"message,omitempty"`
}

type VideoItem struct {
	ItemID          string `json:"item_id"`
	Title           string `json:"title"`
	CoverURL        string `json:"cover_url,omitempty"`
	ShareURL        string `json:"share_url,omitempty"`
	CreateTime      int64  `json:"create_time,omitempty"`
	PlayCount       int64  `json:"play_count,omitempty"`
	DiggCount       int64  `json:"digg_count,omitempty"`
	CommentCount    int64  `json:"comment_count,omitempty"`
	ShareCount      int64  `json:"share_count,omitempty"`
	HighQualityText string `json:"high_quality_text,omitempty"`
	MediaType       string `json:"media_type,omitempty"`
}

type VideoListResult struct {
	Items   []VideoItem `json:"items"`
	Cursor  int64       `json:"cursor,omitempty"`
	HasMore bool        `json:"has_more"`
}

type VideoTextResult struct {
	ItemID          string `json:"item_id"`
	HighQualityText string `json:"high_quality_text"`
	LogID           string `json:"log_id,omitempty"`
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

func ValidateItemID(itemID string) (string, error) {
	id := strings.TrimSpace(itemID)
	if id == "" || len(id) > 128 || strings.ContainsAny(id, " \t\r\n/\\?#") {
		return "", NewFieldError(400, "invalid_input", "请输入有效的抖音作品 ID（item_id）", "item_id")
	}
	return id, nil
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

func BuildPublishPrepPlan(in PublishPrepInput, cliInstalled, writePublishReady bool) (PublishPrepPlan, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return PublishPrepPlan{}, NewFieldError(400, "invalid_input", "请填写投稿标题", "title")
	}
	var cleanTags []string
	seen := map[string]bool{}
	for _, raw := range in.Hashtags {
		tag := strings.TrimSpace(strings.TrimPrefix(raw, "#"))
		if tag == "" {
			continue
		}
		key := strings.ToLower(tag)
		if seen[key] {
			continue
		}
		seen[key] = true
		cleanTags = append(cleanTags, "#"+tag)
		if len(cleanTags) >= 8 {
			break
		}
	}
	desc := strings.TrimSpace(in.Description)
	captionParts := []string{title}
	if desc != "" {
		captionParts = append(captionParts, desc)
	}
	if len(cleanTags) > 0 {
		captionParts = append(captionParts, strings.Join(cleanTags, " "))
	}
	caption := strings.Join(captionParts, "\n")

	ratio := "9:16"
	compatible := true
	var warnings []string
	if in.Width > 0 && in.Height > 0 {
		switch {
		case in.Height > in.Width:
			ratio = "9:16"
			if in.Width*16 != in.Height*9 {
				warnings = append(warnings, fmt.Sprintf("当前工程分辨率为 %dx%d，建议输出 1080x1920 标准竖屏比例", in.Width, in.Height))
			}
		case in.Width > in.Height:
			ratio = "16:9"
			warnings = append(warnings, "当前工程为横屏 16:9；若主投抖音信息流竖屏推荐，建议在剪映或剪辑台衍生 9:16 版本")
		default:
			ratio = "1:1"
		}
		if in.Width < 720 && in.Height < 720 {
			compatible = false
			warnings = append(warnings, "成片分辨率低于 720p，可能影响抖音高清画质审核")
		}
	}
	if in.DurationSec > 900 {
		warnings = append(warnings, "成片时长超过 15 分钟，请确认账号已开通长视频投稿权限")
	}
	if warnings == nil {
		warnings = []string{}
	}

	mode := "jianying_bridge_only"
	flow := []string{
		"1. 在有声剪辑台点击「导出剪映草稿包」或「流式渲染 MP4」生成成片与工程文件。",
		"2. 剪映打开草稿包或导入 MP4，一键登录抖音创作者账号并粘贴下方生成好的标题与话题文案。",
	}
	dryRunCmd := ""
	if cliInstalled {
		if writePublishReady {
			mode = "cli_direct_write"
			flow = []string{
				"1. 当前内置 douyin-open-cli 已检测到投稿写接口权限，支持预览参数后二次确认发布。",
				"2. 如需二次精剪字幕与特效，也可同步导出剪映草稿包一键分发。",
			}
			dryRunCmd = "douyin-open-cli video publish --dry-run"
		} else {
			mode = "cli_read_plus_jianying_bridge"
			flow = []string{
				"1. 当前官方 douyin-open-cli 版本已启用只读数据、逐字稿提取与扫码鉴权；个人直接投稿接口受平台风控策略收敛。",
				"2. 点击下方「导出剪映草稿包」或「流式渲染 MP4」，在剪映 / 抖音创作者中心一键粘贴已排版文案完成发布。",
				"3. 发布后可在「作品与收藏文案提取」中通过 douyin-open-cli 实时拉取发布列表与互动复盘。",
			}
		}
	}

	return PublishPrepPlan{
		Title:             title,
		FormattedCaption:  caption,
		AspectRatio:       ratio,
		SpecCompatible:    compatible,
		Warnings:          warnings,
		CLICapabilityMode: mode,
		RecommendedFlow:   flow,
		JianyingReady:     strings.TrimSpace(in.ProjectID) != "",
		DryRunCommand:     dryRunCmd,
	}, nil
}
