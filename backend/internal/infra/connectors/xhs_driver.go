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

// XHSDriver integrates xiaohongshu-cli (xhs) for isolated Cookie/QR login,
// trending note keyword search, and Markdown + image asset extraction.
type XHSDriver struct {
	dataDir    string
	meta       connector.Meta
	versionURL string
}

func NewXHSDriver(dataDir string) *XHSDriver {
	return &XHSDriver{
		dataDir:    dataDir,
		versionURL: "https://pypi.org/pypi/xiaohongshu-cli/json",
		meta: connector.Meta{
			Code:          "xiaohongshu",
			Name:          "小红书 · xhs CLI",
			Vendor:        "xiaohongshu-cli (Python / uv)",
			Category:      "social_notes",
			Description:   "集成社区高星 xiaohongshu-cli（xhs），支持按用户隔离 Cookie / 二维码鉴权、关键词检索爆款笔记、提取正文与无水印配图启发图像/漫剧创作。",
			AuthMode:      "qr_or_cookie",
			InstallMethod: "python_uv_pip",
			DocsURL:       "https://github.com/jackwener/xiaohongshu-cli",
			Capabilities: []string{
				"auth.qr_or_cookie",
				"notes.search",
				"notes.read",
				"topics.list",
			},
			ResourceKinds:  []string{"notes", "topics"},
			SkillSlug:      "xiaohongshu-assistant",
			EnvOverrideKey: "XHS_CLI_BIN",
		},
	}
}

func (x *XHSDriver) Meta() connector.Meta { return x.meta }

func (x *XHSDriver) localManagedCandidates() []string {
	venv := filepath.Join(x.dataDir, "connectors", "xiaohongshu", "venv")
	if runtime.GOOS == "windows" {
		return []string{
			filepath.Join(venv, "Scripts", "xhs.exe"),
			filepath.Join(venv, "Scripts", "xiaohongshu-cli.exe"),
		}
	}
	return []string{
		filepath.Join(venv, "bin", "xhs"),
		filepath.Join(venv, "bin", "xiaohongshu-cli"),
	}
}

func (x *XHSDriver) resolveBin(cfg connector.ConfigState) string {
	return resolveBinaryFromCandidates(cfg.BinaryOverride, "XHS_CLI_BIN", x.localManagedCandidates(), "xhs", "xiaohongshu-cli")
}

func (x *XHSDriver) Status(ctx context.Context, userSegment string, cfg connector.ConfigState) (connector.StatusReport, error) {
	bin := x.resolveBin(cfg)
	rep := connector.StatusReport{
		Meta:              x.meta,
		Enabled:           cfg.Enabled,
		BinaryOverride:    cfg.BinaryOverride,
		Installed:         bin != "",
		BinaryPath:        bin,
		AuthIsolationMode: "per_user_home_dir",
		PrereqHint:        "推荐服务端通过 uv tool install xiaohongshu-cli 或 Python venv 安装，或设置 XHS_CLI_BIN。",
	}
	if bin != "" {
		rep.Version = probeVersionString(ctx, x.dataDir, "xiaohongshu", bin)
		if cfg.Enabled && userSegment != "" {
			out, _, err := runSandboxedCLI(ctx, x.dataDir, "xiaohongshu", bin, userSegment, 10*time.Second, nil, "status", "--json")
			if err == nil || out != "" {
				logged, label := parseXHSStatus(out)
				rep.LoggedIn = logged
				rep.AccountLabel = label
			}
			if !rep.LoggedIn {
				_, _, _, _, userDir, dErr := connectorSandboxDirs(x.dataDir, "xiaohongshu", userSegment)
				if dErr == nil && userDir != "" {
					if rawCookie, rErr := os.ReadFile(filepath.Join(userDir, "config", "cookie.txt")); rErr == nil && len(strings.TrimSpace(string(rawCookie))) > 0 {
						rep.LoggedIn = true
						rep.AccountLabel = "cookie-configured"
					}
				}
			}
			if rep.LoggedIn {
				rep.CredentialStatus = "valid"
			} else {
				rep.CredentialStatus = "unauthenticated"
			}
		}
	} else {
		rep.Message = "服务端尚未检测到 xhs / xiaohongshu-cli，可点击一键安装或填写路径覆盖。"
	}
	latest := fetchJSONVersionField(ctx, x.versionURL, func(m map[string]any) string {
		if info, ok := m["info"].(map[string]any); ok {
			return firstNonEmptyString(info, "version")
		}
		return ""
	})
	if latest != "" {
		rep.LatestVersion = latest
		if rep.Installed && rep.Version != "" && rep.Version != latest {
			rep.UpdateAvailable = true
		}
	}
	return rep, nil
}

func parseXHSStatus(raw string) (bool, string) {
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
			if st := strings.ToLower(firstNonEmptyString(obj, "status")); st == "logged_in" || st == "authenticated" || st == "valid" {
				logged = true
			}
		}
		label := firstNonEmptyString(obj, "nickname", "user_id", "red_id", "username")
		return logged, label
	}
	lower := strings.ToLower(trimmed)
	return strings.Contains(lower, "logged in") || strings.Contains(lower, "valid"), ""
}

func (x *XHSDriver) InstallOrUpgrade(ctx context.Context, cfg connector.ConfigState) (connector.StatusReport, error) {
	venv := filepath.Join(x.dataDir, "connectors", "xiaohongshu", "venv")
	if err := nativefs.EnsurePrivateDirectory(filepath.Dir(venv)); err != nil {
		return connector.StatusReport{}, connector.NewError(500, "storage_error", "创建小红书 CLI 安装目录失败")
	}
	if uvPath, err := exec.LookPath("uv"); err == nil {
		out, errOut, runErr := runSandboxedCLI(
			ctx, x.dataDir, "xiaohongshu", uvPath, "", 120*time.Second, nil,
			"pip", "install", "--python", venv, "-U", "xiaohongshu-cli",
		)
		if runErr == nil {
			st, _ := x.Status(ctx, "", cfg)
			st.Message = "已通过 uv 安装/升级 xiaohongshu-cli"
			return st, nil
		}
		_ = out
		_ = errOut
	}
	pyBin, err := exec.LookPath("python3")
	if err != nil {
		pyBin, err = exec.LookPath("python")
	}
	if err != nil {
		return connector.StatusReport{}, connector.NewError(503, "connector_install_failed", "服务端未检测到 uv 或 Python 环境，无法在线安装 xiaohongshu-cli；请安装 uv/Python 后再试，或设置 XHS_CLI_BIN")
	}
	_, errOut, vErr := runSandboxedCLI(ctx, x.dataDir, "xiaohongshu", pyBin, "", 60*time.Second, nil, "-m", "venv", venv)
	if vErr != nil {
		return connector.StatusReport{}, connector.NewError(502, "connector_install_failed", fmt.Sprintf("创建 Python venv 失败: %s", errOut))
	}
	pipBin := filepath.Join(venv, "bin", "pip")
	if runtime.GOOS == "windows" {
		pipBin = filepath.Join(venv, "Scripts", "pip.exe")
	}
	pipCache := filepath.Join(x.dataDir, "connectors", "xiaohongshu", "cache", "pip")
	_ = nativefs.EnsurePrivateDirectory(pipCache)
	pipEnv := map[string]string{
		"PIP_CACHE_DIR":                 pipCache,
		"PIP_DISABLE_PIP_VERSION_CHECK": "1",
	}
	out, errOut, pErr := runSandboxedCLI(ctx, x.dataDir, "xiaohongshu", pipBin, "", 120*time.Second, pipEnv, "install", "-U", "xiaohongshu-cli")
	if pErr != nil {
		detail := errOut
		if detail == "" {
			detail = out
		}
		return connector.StatusReport{}, connector.NewError(502, "connector_install_failed", fmt.Sprintf("pip 安装 xiaohongshu-cli 失败: %s", detail))
	}
	st, stErr := x.Status(ctx, "", cfg)
	if stErr != nil {
		return st, stErr
	}
	st.Message = "小红书 xiaohongshu-cli (xhs) 安装/升级成功"
	return st, nil
}

func (x *XHSDriver) syncCookieArtifacts(ctx context.Context, bin, userSegment, userDir, cookie string) {
	// Persist xhs-cli cookies.json format under user sandbox home (~/.xhs-cli/cookies.json)
	// so CLI commands can read per-user isolated cookies without manual re-entry.
	xhsDir := filepath.Join(userDir, ".xhs-cli")
	if nativefs.EnsurePrivateDirectory(xhsDir) == nil {
		cookieMap := map[string]string{}
		for _, part := range strings.Split(cookie, ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			k, v, ok := strings.Cut(part, "=")
			if !ok {
				continue
			}
			key := strings.TrimSpace(k)
			val := strings.TrimSpace(v)
			if key != "" && val != "" {
				cookieMap[key] = val
			}
		}
		if len(cookieMap) > 0 {
			if rawJSON, err := json.MarshalIndent(cookieMap, "", "  "); err == nil {
				_ = os.WriteFile(filepath.Join(xhsDir, "cookies.json"), rawJSON, 0o600)
			}
		}
	}
	if bin != "" {
		_, _, _ = runSandboxedCLI(ctx, x.dataDir, "xiaohongshu", bin, userSegment, 8*time.Second, map[string]string{"XHS_COOKIE": cookie}, "login", "--cookie", cookie)
	}
}

func (x *XHSDriver) userCookieEnv(userSegment string) map[string]string {
	if userSegment == "" {
		return nil
	}
	_, _, _, _, userDir, err := connectorSandboxDirs(x.dataDir, "xiaohongshu", userSegment)
	if err != nil || userDir == "" {
		return nil
	}
	rawCookie, err := os.ReadFile(filepath.Join(userDir, "config", "cookie.txt"))
	if err != nil {
		return nil
	}
	cookie := strings.TrimSpace(string(rawCookie))
	if cookie == "" {
		return nil
	}
	return map[string]string{"XHS_COOKIE": cookie}
}

func (x *XHSDriver) BeginAuth(ctx context.Context, userSegment string, cfg connector.ConfigState, in connector.AuthBeginInput) (connector.AuthBeginResult, error) {
	if cookie := strings.TrimSpace(in.Cookie); cookie != "" {
		_, _, _, _, userDir, err := connectorSandboxDirs(x.dataDir, "xiaohongshu", userSegment)
		if err != nil {
			return connector.AuthBeginResult{}, connector.NewError(500, "storage_error", "创建小红书 Cookie 隔离目录失败")
		}
		if wErr := os.WriteFile(filepath.Join(userDir, "config", "cookie.txt"), []byte(cookie), 0o600); wErr != nil {
			return connector.AuthBeginResult{}, connector.NewError(500, "storage_error", "保存小红书 Cookie 失败")
		}
		x.syncCookieArtifacts(ctx, x.resolveBin(cfg), userSegment, userDir, cookie)
		return connector.AuthBeginResult{
			Status:       "success",
			AccountLabel: "cookie-configured",
			Instructions: "已将当前用户的小红书 Cookie 安全隔离保存至个人沙箱目录，可直接检索与提取笔记。",
		}, nil
	}
	bin := x.resolveBin(cfg)
	if bin == "" {
		return connector.AuthBeginResult{}, connector.NewError(503, "connector_cli_not_installed", "小红书 xhs CLI 尚未安装，请先在后台安装或配置路径")
	}
	out, errOut, _ := runSandboxedCLI(ctx, x.dataDir, "xiaohongshu", bin, userSegment, 8*time.Second, nil, "login", "--qrcode")
	combined := out + "\n" + errOut
	authURL := extractAllowedAuthURL(combined, "xiaohongshu.com", "xhslink.com")
	if authURL != "" {
		return connector.AuthBeginResult{
			Status:       "pending",
			AuthURL:      authURL,
			Instructions: "请使用小红书手机 App 扫描下方二维码确认授权，完成后点击「核对授权状态」。",
			GuideURL:     x.meta.DocsURL,
		}, nil
	}
	return connector.AuthBeginResult{
		Status:       "manual_required",
		Instructions: "当前服务端运行在无头容器环境中，xhs CLI 扫码流程依赖桌面浏览器（Camoufox）且未返回有效的小红书二维码链接。请直接使用上方 Cookie 方式完成隔离授权：在浏览器登录 xiaohongshu.com → F12 开发者工具复制 Cookie（含 a1 与 web_session）→ 粘贴后点击「保存隔离 Cookie」。",
		GuideURL:     x.meta.DocsURL,
	}, nil
}

func (x *XHSDriver) CompleteAuth(ctx context.Context, userSegment string, cfg connector.ConfigState) (connector.AuthCompleteResult, error) {
	st, err := x.Status(ctx, userSegment, cfg)
	if err != nil {
		return connector.AuthCompleteResult{}, err
	}
	if st.LoggedIn {
		return connector.AuthCompleteResult{
			Status:       "success",
			LoggedIn:     true,
			AccountLabel: st.AccountLabel,
			Message:      "小红书授权状态已就绪",
		}, nil
	}
	return connector.AuthCompleteResult{
		Status:            "pending",
		LoggedIn:          false,
		RetryAfterSeconds: 2,
		Message:           "尚未检测到有效的小红书登录态，请粘贴有效 Cookie 或确认扫码完成后重试。",
	}, nil
}

func (x *XHSDriver) Logout(ctx context.Context, userSegment string, cfg connector.ConfigState) error {
	_, _, _, _, userDir, err := connectorSandboxDirs(x.dataDir, "xiaohongshu", userSegment)
	if err == nil && userDir != "" {
		_ = os.Remove(filepath.Join(userDir, "config", "cookie.txt"))
		_ = os.Remove(filepath.Join(userDir, ".xhs-cli", "cookies.json"))
	}
	bin := x.resolveBin(cfg)
	if bin != "" {
		_, _, _ = runSandboxedCLI(ctx, x.dataDir, "xiaohongshu", bin, userSegment, 8*time.Second, nil, "logout")
	}
	return nil
}

func (x *XHSDriver) ListResources(ctx context.Context, userSegment string, cfg connector.ConfigState, q connector.ResourceQuery) (connector.ResourceListResult, error) {
	bin := x.resolveBin(cfg)
	if bin == "" {
		return connector.ResourceListResult{}, connector.NewError(503, "connector_cli_not_installed", "小红书 xhs CLI 尚未安装，请先在后台安装")
	}
	query := strings.TrimSpace(q.Query)
	if query == "" {
		query = "视觉设计"
	}
	args := []string{"search", query, "--json"}
	if strings.EqualFold(strings.TrimSpace(q.Kind), "topics") {
		args = []string{"topics", query, "--json"}
	}
	out, errOut, err := runSandboxedCLI(ctx, x.dataDir, "xiaohongshu", bin, userSegment, defaultCLITimeout, x.userCookieEnv(userSegment), args...)
	if err != nil && out == "" {
		return connector.ResourceListResult{}, connector.NewError(502, "connector_cli_error", fmt.Sprintf("检索小红书笔记失败: %s", errOut))
	}
	rows := extractRowsFromAny(out)
	items := make([]connector.ResourceItem, 0, len(rows))
	for _, row := range rows {
		id := firstNonEmptyString(row, "note_id", "id")
		title := firstNonEmptyString(row, "title", "display_title", "desc")
		if id == "" && title == "" {
			continue
		}
		items = append(items, connector.ResourceItem{
			ID:        id,
			Kind:      "xhs_note",
			Title:     title,
			Summary:   firstNonEmptyString(row, "desc", "content"),
			CoverURL:  firstNonEmptyString(row, "cover", "cover_url"),
			SourceURL: firstNonEmptyString(row, "url", "note_url"),
			Author:    firstNonEmptyString(row, "author", "nickname"),
		})
	}
	return connector.ResourceListResult{Items: items}, nil
}

func (x *XHSDriver) ReadResource(ctx context.Context, userSegment string, cfg connector.ConfigState, id, _ string) (connector.ResourceContent, error) {
	bin := x.resolveBin(cfg)
	if bin == "" {
		return connector.ResourceContent{}, connector.NewError(503, "connector_cli_not_installed", "小红书 xhs CLI 尚未安装")
	}
	out, errOut, err := runSandboxedCLI(ctx, x.dataDir, "xiaohongshu", bin, userSegment, defaultCLITimeout, x.userCookieEnv(userSegment), "read", id, "--json")
	if err != nil && out == "" {
		return connector.ResourceContent{}, connector.NewError(502, "connector_cli_error", fmt.Sprintf("读取小红书笔记详情失败: %s", errOut))
	}
	var obj map[string]any
	if json.Unmarshal([]byte(out), &obj) == nil {
		if data, ok := obj["data"].(map[string]any); ok {
			obj = data
		}
		var imgs []string
		if rawImgs, ok := obj["images"].([]any); ok {
			for _, u := range rawImgs {
				if s := strings.TrimSpace(fmt.Sprint(u)); s != "" && s != "<nil>" {
					imgs = append(imgs, s)
				}
			}
		}
		text := firstNonEmptyString(obj, "desc", "content", "text", "body")
		title := firstNonEmptyString(obj, "title")
		if text != "" || title != "" {
			return connector.ResourceContent{
				ID:        id,
				Kind:      "xhs_note",
				Title:     title,
				Text:      text,
				ImageURLs: imgs,
				Author:    firstNonEmptyString(obj, "nickname", "author"),
			}, nil
		}
	}
	return connector.ResourceContent{ID: id, Kind: "xhs_note", Text: out}, nil
}

func (x *XHSDriver) PreparePublish(_ context.Context, _ connector.ConfigState, _ connector.PublishPrepInput) (connector.PublishPrepPlan, error) {
	return connector.PublishPrepPlan{}, connector.NewError(400, "connector_unsupported_action", "小红书连接器当前聚焦爆款笔记检索与图文灵感提取")
}
