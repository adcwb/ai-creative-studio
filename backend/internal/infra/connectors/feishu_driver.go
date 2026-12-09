package connectors

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/nativefs"
)

// FeishuDriver integrates official @larksuite/cli (lark-cli) for enterprise Feishu/Lark
// docs, knowledge base, drive, and user-isolated OAuth authorization.
type FeishuDriver struct {
	dataDir    string
	meta       connector.Meta
	versionURL string
}

func NewFeishuDriver(dataDir string) *FeishuDriver {
	return &FeishuDriver{
		dataDir:    dataDir,
		versionURL: "https://registry.npmmirror.com/@larksuite/cli/latest",
		meta: connector.Meta{
			Code:          "feishu",
			Name:          "飞书 · Lark CLI",
			Vendor:        "Lark / Feishu (@larksuite/cli)",
			Category:      "workspace_docs",
			Description:   "集成飞书官方开源 lark-cli，支持企业云文档、Wiki 知识库与云盘脚本策划案的检索与正文读取，供漫剧与图像工作台直接使用。",
			AuthMode:      "oauth_device_url",
			InstallMethod: "npm_package",
			DocsURL:       "https://github.com/larksuite/cli",
			Capabilities: []string{
				"auth.oauth_link",
				"docs.search",
				"docs.read",
				"drive.list",
			},
			ResourceKinds:  []string{"docs", "drive"},
			SkillSlug:      "feishu-assistant",
			EnvOverrideKey: "FEISHU_CLI_BIN",
		},
	}
}

func (f *FeishuDriver) Meta() connector.Meta { return f.meta }

func (f *FeishuDriver) localManagedCandidates() []string {
	prefix := filepath.Join(f.dataDir, "connectors", "feishu", "npm")
	if runtime.GOOS == "windows" {
		return []string{
			filepath.Join(prefix, "lark-cli.cmd"),
			filepath.Join(prefix, "lark-cli.exe"),
			filepath.Join(prefix, "node_modules", ".bin", "lark-cli.cmd"),
		}
	}
	return []string{
		filepath.Join(prefix, "bin", "lark-cli"),
		filepath.Join(prefix, "node_modules", ".bin", "lark-cli"),
	}
}

func (f *FeishuDriver) resolveBin(cfg connector.ConfigState) string {
	return resolveBinaryFromCandidates(cfg.BinaryOverride, "FEISHU_CLI_BIN", f.localManagedCandidates(), "lark-cli", "feishu-cli")
}

func (f *FeishuDriver) Status(ctx context.Context, userSegment string, cfg connector.ConfigState) (connector.StatusReport, error) {
	bin := f.resolveBin(cfg)
	rep := connector.StatusReport{
		Meta:              f.meta,
		Enabled:           cfg.Enabled,
		BinaryOverride:    cfg.BinaryOverride,
		Installed:         bin != "",
		BinaryPath:        bin,
		AuthIsolationMode: "per_user_home_dir",
		PrereqHint:        "官方通过 npm i -g @larksuite/cli 安装（需服务端具备 Node.js/npm，或配置 FEISHU_CLI_BIN）。",
	}
	if bin != "" {
		rep.Version = probeVersionString(ctx, f.dataDir, "feishu", bin)
		if cfg.Enabled && userSegment != "" {
			out, _, err := runSandboxedCLI(ctx, f.dataDir, "feishu", bin, userSegment, 10*time.Second, nil, "auth", "status", "--output", "json")
			if err == nil || out != "" {
				logged, label := parseFeishuAuthStatus(out)
				rep.LoggedIn = logged
				rep.AccountLabel = label
				if logged {
					rep.CredentialStatus = "valid"
				} else {
					rep.CredentialStatus = "unauthenticated"
				}
			}
		}
	} else {
		rep.Message = "服务端尚未检测到 lark-cli，可点击一键安装（需 Node/npm 环境）或填写路径覆盖。"
	}
	latest := fetchJSONVersionField(ctx, f.versionURL, func(m map[string]any) string {
		return firstNonEmptyString(m, "version")
	})
	if latest != "" {
		rep.LatestVersion = latest
		if rep.Installed && rep.Version != "" && rep.Version != latest {
			rep.UpdateAvailable = true
		}
	}
	return rep, nil
}

func parseFeishuAuthStatus(raw string) (bool, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false, ""
	}
	var obj map[string]any
	if json.Unmarshal([]byte(trimmed), &obj) == nil {
		if data, ok := obj["data"].(map[string]any); ok {
			obj = data
		}
		logged, _ := obj["logged_in"].(bool)
		if !logged {
			if st := strings.ToLower(firstNonEmptyString(obj, "status", "credential_status")); st == "authenticated" || st == "valid" || st == "logged_in" {
				logged = true
			}
		}
		label := firstNonEmptyString(obj, "open_id", "user_name", "name", "email", "tenant_key")
		return logged, label
	}
	lower := strings.ToLower(trimmed)
	return strings.Contains(lower, "logged in") || strings.Contains(lower, "authenticated"), ""
}

func (f *FeishuDriver) InstallOrUpgrade(ctx context.Context, cfg connector.ConfigState) (connector.StatusReport, error) {
	npmPath, err := exec.LookPath("npm")
	if err != nil {
		return connector.StatusReport{}, connector.NewError(503, "connector_install_failed", "服务端容器未检测到 npm/Node.js 环境，无法在线安装 @larksuite/cli；请重新构建部署包含 Node.js 的 Docker 镜像或设置 FEISHU_CLI_BIN")
	}
	prefix := filepath.Join(f.dataDir, "connectors", "feishu", "npm")
	if err := nativefs.EnsurePrivateDirectory(prefix); err != nil {
		return connector.StatusReport{}, connector.NewError(500, "storage_error", "创建飞书 CLI 安装目录失败")
	}
	npmCache := filepath.Join(f.dataDir, "connectors", "feishu", "cache", "npm")
	_ = nativefs.EnsurePrivateDirectory(npmCache)
	npmEnv := map[string]string{
		"NPM_CONFIG_CACHE":           npmCache,
		"NPM_CONFIG_UPDATE_NOTIFIER": "false",
	}
	out, errOut, runErr := runSandboxedCLI(
		ctx, f.dataDir, "feishu", npmPath, "", 120*time.Second, npmEnv,
		"install", "--prefix", prefix, "@larksuite/cli@latest", "--registry=https://registry.npmmirror.com", "--no-audit", "--no-fund",
	)
	if runErr != nil {
		outFallback, errOutFallback, fallbackErr := runSandboxedCLI(
			ctx, f.dataDir, "feishu", npmPath, "", 120*time.Second, npmEnv,
			"install", "--prefix", prefix, "@larksuite/cli@latest", "--registry=https://registry.npmjs.org", "--no-audit", "--no-fund",
		)
		if fallbackErr == nil {
			runErr = nil
			out, errOut = outFallback, errOutFallback
		} else {
			if errOutFallback != "" {
				errOut = errOutFallback
			} else if outFallback != "" {
				out = outFallback
			}
			runErr = fallbackErr
		}
	}
	if runErr != nil {
		detail := errOut
		if detail == "" {
			detail = out
		}
		return connector.StatusReport{}, connector.NewError(502, "connector_install_failed", fmt.Sprintf("安装 @larksuite/cli 失败: %s", detail))
	}
	st, err := f.Status(ctx, "", cfg)
	if err != nil {
		return st, err
	}
	st.Message = "飞书官方 @larksuite/cli 安装/升级成功"
	return st, nil
}

func (f *FeishuDriver) BeginAuth(ctx context.Context, userSegment string, cfg connector.ConfigState, in connector.AuthBeginInput) (connector.AuthBeginResult, error) {
	bin := f.resolveBin(cfg)
	if bin == "" {
		return connector.AuthBeginResult{}, connector.NewError(503, "connector_cli_not_installed", "飞书 lark-cli 尚未安装，请先在后台安装或配置路径")
	}
	if strings.TrimSpace(in.AppID) != "" && strings.TrimSpace(in.AppSecret) != "" {
		_, _, _, _, userDir, err := connectorSandboxDirs(f.dataDir, "feishu", userSegment)
		if err == nil && userDir != "" {
			credBytes, _ := json.Marshal(map[string]string{
				"app_id":     strings.TrimSpace(in.AppID),
				"app_secret": strings.TrimSpace(in.AppSecret),
			})
			_ = os.WriteFile(filepath.Join(userDir, "config", "app_credentials.json"), credBytes, 0o600)
		}
	}
	envExtra := map[string]string{}
	if strings.TrimSpace(in.AppID) != "" {
		envExtra["LARK_APP_ID"] = strings.TrimSpace(in.AppID)
	}
	if strings.TrimSpace(in.AppSecret) != "" {
		envExtra["LARK_APP_SECRET"] = strings.TrimSpace(in.AppSecret)
	}
	args := []string{"auth", "login", "--recommend"}
	if in.Force {
		args = append(args, "--force")
	}
	// lark-cli may wait for browser callback; run bounded capture (6s) to grab authorization URL.
	out, errOut, _ := runSandboxedCLI(ctx, f.dataDir, "feishu", bin, userSegment, 6*time.Second, envExtra, args...)
	combined := out + "\n" + errOut
	authURL := httpURLRe.FindString(combined)
	if authURL != "" {
		return connector.AuthBeginResult{
			Status:       "pending",
			AuthURL:      authURL,
			Instructions: "请在浏览器中打开下方飞书授权链接并确认权限，完成后点击「核对授权状态」。",
			GuideURL:     "https://github.com/larksuite/cli",
		}, nil
	}
	st, _ := f.Status(ctx, userSegment, cfg)
	if st.LoggedIn {
		return connector.AuthBeginResult{
			Status:       "success",
			AccountLabel: st.AccountLabel,
			Instructions: "当前飞书账号已处于有效授权状态。",
		}, nil
	}
	return connector.AuthBeginResult{
		Status:       "pending",
		Instructions: "已尝试触发 lark-cli auth login；若尚未配置飞书应用，请填写企业自建应用 App ID 与 App Secret，或点击下方指南查看应用创建流程。",
		GuideURL:     "https://github.com/larksuite/cli",
	}, nil
}

func (f *FeishuDriver) CompleteAuth(ctx context.Context, userSegment string, cfg connector.ConfigState) (connector.AuthCompleteResult, error) {
	st, err := f.Status(ctx, userSegment, cfg)
	if err != nil {
		return connector.AuthCompleteResult{}, err
	}
	if st.LoggedIn {
		return connector.AuthCompleteResult{
			Status:       "success",
			LoggedIn:     true,
			AccountLabel: st.AccountLabel,
			Message:      "飞书账号授权验证成功",
		}, nil
	}
	return connector.AuthCompleteResult{
		Status:            "pending",
		LoggedIn:          false,
		RetryAfterSeconds: 2,
		Message:           "尚未检测到有效的飞书登录态，请在浏览器确认授权后再试。",
	}, nil
}

func (f *FeishuDriver) Logout(ctx context.Context, userSegment string, cfg connector.ConfigState) error {
	bin := f.resolveBin(cfg)
	if bin == "" {
		return connector.NewError(503, "connector_cli_not_installed", "飞书 lark-cli 尚未安装")
	}
	out, errOut, err := runSandboxedCLI(ctx, f.dataDir, "feishu", bin, userSegment, 10*time.Second, nil, "auth", "logout")
	if err != nil {
		return connector.NewError(502, "connector_cli_error", fmt.Sprintf("退出飞书登录失败: %s %s", out, errOut))
	}
	return nil
}

func (f *FeishuDriver) ListResources(ctx context.Context, userSegment string, cfg connector.ConfigState, q connector.ResourceQuery) (connector.ResourceListResult, error) {
	bin := f.resolveBin(cfg)
	if bin == "" {
		return connector.ResourceListResult{}, connector.NewError(503, "connector_cli_not_installed", "飞书 lark-cli 尚未安装，请先在后台安装")
	}
	kind := strings.TrimSpace(q.Kind)
	args := []string{"doc", "search"}
	if kind == "drive" {
		args = []string{"drive", "list"}
	}
	if strings.TrimSpace(q.Query) != "" {
		args = append(args, "--query", strings.TrimSpace(q.Query))
	}
	args = append(args, "--output", "json")
	out, errOut, err := runSandboxedCLI(ctx, f.dataDir, "feishu", bin, userSegment, defaultCLITimeout, nil, args...)
	if err != nil && out == "" {
		return connector.ResourceListResult{}, connector.NewError(502, "connector_cli_error", fmt.Sprintf("读取飞书文档列表失败: %s", errOut))
	}
	rows := extractRowsFromAny(out)
	items := make([]connector.ResourceItem, 0, len(rows))
	for _, row := range rows {
		id := firstNonEmptyString(row, "token", "doc_token", "document_id", "id")
		title := firstNonEmptyString(row, "title", "name", "subject")
		if id == "" && title == "" {
			continue
		}
		items = append(items, connector.ResourceItem{
			ID:        id,
			Kind:      firstNonEmptyString(row, "type", "doc_type", "kind"),
			Title:     title,
			Summary:   firstNonEmptyString(row, "summary", "snippet"),
			SourceURL: firstNonEmptyString(row, "url", "source_url"),
			Author:    firstNonEmptyString(row, "owner_name", "author"),
			UpdatedAt: firstNonEmptyString(row, "updated_at", "modify_time"),
		})
	}
	return connector.ResourceListResult{Items: items}, nil
}

func (f *FeishuDriver) ReadResource(ctx context.Context, userSegment string, cfg connector.ConfigState, id, _ string) (connector.ResourceContent, error) {
	bin := f.resolveBin(cfg)
	if bin == "" {
		return connector.ResourceContent{}, connector.NewError(503, "connector_cli_not_installed", "飞书 lark-cli 尚未安装")
	}
	out, errOut, err := runSandboxedCLI(ctx, f.dataDir, "feishu", bin, userSegment, defaultCLITimeout, nil, "doc", "get", id, "--output", "json")
	if err != nil && out == "" {
		return connector.ResourceContent{}, connector.NewError(502, "connector_cli_error", fmt.Sprintf("读取飞书文档正文失败: %s", errOut))
	}
	var obj map[string]any
	if json.Unmarshal([]byte(out), &obj) == nil {
		if data, ok := obj["data"].(map[string]any); ok {
			obj = data
		}
		text := firstNonEmptyString(obj, "content", "markdown", "text", "body")
		if text != "" {
			return connector.ResourceContent{
				ID:        id,
				Kind:      "feishu_doc",
				Title:     firstNonEmptyString(obj, "title", "name"),
				Text:      text,
				SourceURL: firstNonEmptyString(obj, "url"),
			}, nil
		}
	}
	return connector.ResourceContent{ID: id, Kind: "feishu_doc", Text: out}, nil
}

func (f *FeishuDriver) PreparePublish(_ context.Context, _ connector.ConfigState, _ connector.PublishPrepInput) (connector.PublishPrepPlan, error) {
	return connector.PublishPrepPlan{}, connector.NewError(400, "connector_unsupported_action", "飞书连接器当前聚焦文档/知识库检索与读取，暂不适用于短视频发布预检")
}
