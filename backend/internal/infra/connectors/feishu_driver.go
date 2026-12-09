package connectors

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/nativefs"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

const (
	defaultFeishuAPIBase      = "https://open.feishu.cn"
	defaultFeishuAccountsBase = "https://accounts.feishu.cn"
	feishuOAuthScopes         = "docx:document:readonly drive:drive:readonly wiki:wiki:readonly offline_access"
	feishuOAuthStateTTL       = 10 * time.Minute
)

type feishuOAuthStateRecord struct {
	UserSegment string    `json:"user_segment"`
	AppID       string    `json:"app_id"`
	AppSecret   string    `json:"app_secret"`
	RedirectURI string    `json:"redirect_uri"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type feishuOAuthToken struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	AppID        string    `json:"app_id,omitempty"`
	OpenID       string    `json:"open_id,omitempty"`
	UserName     string    `json:"user_name,omitempty"`
	Email        string    `json:"email,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// FeishuDriver integrates official @larksuite/cli (lark-cli) and platform-level Feishu OAuth 2.0
// so personal end-users can scan a QR code on mobile without creating individual developer apps.
type FeishuDriver struct {
	dataDir              string
	meta                 connector.Meta
	versionURL           string
	apiBase              string
	accountsBase         string
	httpClient           *http.Client
	allowLoopbackForTest bool
}

func NewFeishuDriver(dataDir string) *FeishuDriver {
	apiBase := strings.TrimRight(strings.TrimSpace(os.Getenv("FEISHU_API_BASE")), "/")
	if apiBase == "" {
		apiBase = defaultFeishuAPIBase
	}
	accountsBase := strings.TrimRight(strings.TrimSpace(os.Getenv("FEISHU_ACCOUNTS_BASE")), "/")
	if accountsBase == "" {
		accountsBase = defaultFeishuAccountsBase
	}
	return &FeishuDriver{
		dataDir:      dataDir,
		versionURL:   "https://registry.npmmirror.com/@larksuite/cli/latest",
		apiBase:      apiBase,
		accountsBase: accountsBase,
		httpClient:   &http.Client{Timeout: 15 * time.Second},
		meta: connector.Meta{
			Code:          "feishu",
			Name:          "飞书 · Lark CLI",
			Vendor:        "Lark / Feishu (@larksuite/cli)",
			Category:      "workspace_docs",
			Description:   "集成飞书官方 @larksuite/cli 与平台级 OAuth 扫码登录，支持个人用户直接微信/飞书扫码授权访问云文档、Wiki 与云盘策划案，无需自建开发者应用。",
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

func (f *FeishuDriver) resolveOAuthSettings(cfg connector.ConfigState) (appID, appSecret, redirectURI string) {
	appID = strings.TrimSpace(cfg.OAuthAppID)
	if appID == "" {
		appID = strings.TrimSpace(os.Getenv("FEISHU_APP_ID"))
	}
	appSecret = strings.TrimSpace(cfg.OAuthAppSecret)
	if appSecret == "" {
		appSecret = strings.TrimSpace(os.Getenv("FEISHU_APP_SECRET"))
	}
	redirectURI = strings.TrimSpace(cfg.OAuthRedirectURI)
	if redirectURI == "" {
		redirectURI = strings.TrimSpace(os.Getenv("FEISHU_OAUTH_REDIRECT_URI"))
	}
	return appID, appSecret, redirectURI
}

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

func (f *FeishuDriver) oauthTokenPath(userSegment string) (string, error) {
	_, _, _, _, userDir, err := connectorSandboxDirs(f.dataDir, "feishu", userSegment)
	if err != nil || userDir == "" {
		return "", connector.NewError(500, "storage_error", "无法初始化飞书凭据隔离目录")
	}
	return filepath.Join(userDir, "config", "oauth_token.json"), nil
}

func (f *FeishuDriver) loadUserOAuthToken(userSegment string) (*feishuOAuthToken, bool) {
	if userSegment == "" {
		return nil, false
	}
	tokPath, err := f.oauthTokenPath(userSegment)
	if err != nil {
		return nil, false
	}
	raw, err := os.ReadFile(tokPath)
	if err != nil || len(raw) == 0 {
		return nil, false
	}
	var tok feishuOAuthToken
	if json.Unmarshal(raw, &tok) != nil || strings.TrimSpace(tok.AccessToken) == "" {
		return nil, false
	}
	return &tok, true
}

func (f *FeishuDriver) saveUserOAuthToken(userSegment string, tok *feishuOAuthToken) error {
	tokPath, err := f.oauthTokenPath(userSegment)
	if err != nil {
		return err
	}
	if err := nativefs.EnsurePrivateDirectory(filepath.Dir(tokPath)); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(tok, "", "  ")
	if err != nil {
		return err
	}
	tmp := tokPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, tokPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (f *FeishuDriver) ensureValidUserOAuthToken(ctx context.Context, userSegment string, cfg connector.ConfigState) (*feishuOAuthToken, bool) {
	tok, ok := f.loadUserOAuthToken(userSegment)
	if !ok {
		return nil, false
	}
	if tok.ExpiresAt.IsZero() || time.Now().UTC().Before(tok.ExpiresAt.Add(-2*time.Minute)) {
		return tok, true
	}
	if tok.RefreshToken == "" {
		return nil, false
	}
	appID, appSecret, _ := f.resolveOAuthSettings(cfg)
	if appID == "" || appSecret == "" {
		return nil, false
	}
	refreshed, err := f.refreshOAuthToken(ctx, appID, appSecret, tok.RefreshToken)
	if err != nil {
		return nil, false
	}
	if refreshed.OpenID == "" {
		refreshed.OpenID = tok.OpenID
	}
	if refreshed.UserName == "" {
		refreshed.UserName = tok.UserName
	}
	if refreshed.Email == "" {
		refreshed.Email = tok.Email
	}
	refreshed.AppID = appID
	_ = f.saveUserOAuthToken(userSegment, refreshed)
	return refreshed, true
}

func (f *FeishuDriver) Status(ctx context.Context, userSegment string, cfg connector.ConfigState) (connector.StatusReport, error) {
	bin := f.resolveBin(cfg)
	appID, appSecret, redirectURI := f.resolveOAuthSettings(cfg)
	oauthConfigured := appID != "" && appSecret != ""
	rep := connector.StatusReport{
		Meta:              f.meta,
		Enabled:           cfg.Enabled,
		BinaryOverride:    cfg.BinaryOverride,
		Installed:         bin != "" || oauthConfigured,
		BinaryPath:        bin,
		AuthIsolationMode: "per_user_home_dir",
		OAuthConfigured:   oauthConfigured,
		OAuthAppID:        appID,
		OAuthRedirectURI:  redirectURI,
		PrereqHint:        "管理员配置一次平台飞书 OAuth App ID/Secret 后，个人用户无需自建应用即可直接扫码登录；亦支持 npm i -g @larksuite/cli。",
	}
	if bin != "" {
		rep.Version = probeVersionString(ctx, f.dataDir, "feishu", bin)
	}
	if cfg.Enabled && userSegment != "" {
		if tok, ok := f.ensureValidUserOAuthToken(ctx, userSegment, cfg); ok {
			rep.LoggedIn = true
			rep.CredentialStatus = "valid"
			rep.AccountLabel = firstNonEmptyAny(tok.UserName, tok.Email, tok.OpenID, "feishu-user")
			if !tok.ExpiresAt.IsZero() {
				exp := tok.ExpiresAt
				rep.ExpiresAt = &exp
			}
		} else if bin != "" {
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
	}
	if !rep.Installed {
		rep.Message = "服务端尚未检测到 lark-cli 且未配置平台 OAuth，可点击一键安装或填写平台飞书 OAuth 凭据。"
	}
	latest := fetchJSONVersionField(ctx, f.versionURL, func(m map[string]any) string {
		return firstNonEmptyString(m, "version")
	})
	if latest != "" {
		rep.LatestVersion = latest
		if rep.Version != "" && rep.Version != latest {
			rep.UpdateAvailable = true
		}
	}
	return rep, nil
}

func firstNonEmptyAny(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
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

func (f *FeishuDriver) stateDir() (string, error) {
	dir := filepath.Join(f.dataDir, "connectors", "feishu", "oauth_states")
	if err := nativefs.EnsurePrivateDirectory(dir); err != nil {
		return "", err
	}
	return dir, nil
}

func isValidOAuthStateToken(s string) bool {
	if len(s) < 16 || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func (f *FeishuDriver) createOAuthState(userSegment, appID, appSecret, redirectURI string) (string, time.Time, error) {
	dir, err := f.stateDir()
	if err != nil {
		return "", time.Time{}, err
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", time.Time{}, err
	}
	state := hex.EncodeToString(buf)
	exp := time.Now().UTC().Add(feishuOAuthStateTTL)
	rec := feishuOAuthStateRecord{
		UserSegment: userSegment,
		AppID:       appID,
		AppSecret:   appSecret,
		RedirectURI: redirectURI,
		ExpiresAt:   exp,
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return "", time.Time{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, state+".json"), raw, 0o600); err != nil {
		return "", time.Time{}, err
	}
	return state, exp, nil
}

func (f *FeishuDriver) consumeOAuthState(state string) (*feishuOAuthStateRecord, error) {
	if !isValidOAuthStateToken(state) {
		return nil, connector.NewError(400, "invalid_oauth_state", "授权 state 参数无效，请重新生成二维码")
	}
	dir, err := f.stateDir()
	if err != nil {
		return nil, connector.NewError(500, "storage_error", "无法读取授权状态目录")
	}
	path := filepath.Join(dir, state+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, connector.NewError(400, "invalid_oauth_state", "授权二维码已过期或已被使用，请重新生成后再扫码")
	}
	_ = os.Remove(path)
	var rec feishuOAuthStateRecord
	if json.Unmarshal(raw, &rec) != nil || rec.UserSegment == "" || time.Now().UTC().After(rec.ExpiresAt) {
		return nil, connector.NewError(400, "expired_oauth_state", "授权二维码已过期，请返回工作台重新生成")
	}
	return &rec, nil
}

func (f *FeishuDriver) BeginAuth(ctx context.Context, userSegment string, cfg connector.ConfigState, in connector.AuthBeginInput) (connector.AuthBeginResult, error) {
	platformAppID, platformSecret, platformRedirect := f.resolveOAuthSettings(cfg)
	userAppID := strings.TrimSpace(in.AppID)
	userAppSecret := strings.TrimSpace(in.AppSecret)

	effectiveAppID := platformAppID
	effectiveSecret := platformSecret
	if userAppID != "" && userAppSecret != "" {
		effectiveAppID = userAppID
		effectiveSecret = userAppSecret
	}

	if effectiveAppID != "" && effectiveSecret != "" && !in.Force {
		// If already logged in with OAuth token, report immediately unless forced.
		if tok, ok := f.ensureValidUserOAuthToken(ctx, userSegment, cfg); ok {
			exp := tok.ExpiresAt
			return connector.AuthBeginResult{
				Status:       "success",
				AccountLabel: firstNonEmptyAny(tok.UserName, tok.Email, tok.OpenID, "feishu-user"),
				ExpiresAt:    &exp,
				Instructions: "当前飞书个人账号已处于有效扫码授权状态。",
			}, nil
		}
	}

	if effectiveAppID != "" && effectiveSecret != "" {
		redirectURI := platformRedirect
		if redirectURI == "" && strings.TrimSpace(in.RedirectOrigin) != "" {
			redirectURI = strings.TrimRight(strings.TrimSpace(in.RedirectOrigin), "/") + "/api/v1/connectors/feishu/oauth/callback"
		}
		if redirectURI == "" {
			return connector.AuthBeginResult{}, connector.NewError(400, "connector_config_required", "无法确定 OAuth 回调地址，请管理员在后台配置平台飞书回调 URI 或通过浏览器域名访问")
		}
		state, exp, err := f.createOAuthState(userSegment, effectiveAppID, effectiveSecret, redirectURI)
		if err != nil {
			return connector.AuthBeginResult{}, connector.NewError(500, "storage_error", "创建飞书 OAuth 会话失败")
		}
		q := url.Values{}
		q.Set("client_id", effectiveAppID)
		q.Set("redirect_uri", redirectURI)
		q.Set("state", state)
		q.Set("scope", feishuOAuthScopes)
		authURL := strings.TrimRight(f.accountsBase, "/") + "/open-apis/authen/v1/authorize?" + q.Encode()
		return connector.AuthBeginResult{
			Status:       "pending",
			AuthURL:      authURL,
			ExpiresAt:    &exp,
			Instructions: "请使用飞书手机 App 扫描下方二维码，或点击链接一键确认授权；授权完成后将自动同步至您的个人隔离账号（个人用户无需自建应用）。",
			GuideURL:     f.meta.DocsURL,
		}, nil
	}

	bin := f.resolveBin(cfg)
	if bin != "" {
		if userAppID != "" && userAppSecret != "" {
			_, _, _, _, userDir, err := connectorSandboxDirs(f.dataDir, "feishu", userSegment)
			if err == nil && userDir != "" {
				credBytes, _ := json.Marshal(map[string]string{"app_id": userAppID, "app_secret": userAppSecret})
				_ = os.WriteFile(filepath.Join(userDir, "config", "app_credentials.json"), credBytes, 0o600)
			}
		}
		args := []string{"auth", "login", "--recommend"}
		if in.Force {
			args = append(args, "--force")
		}
		out, errOut, _ := runSandboxedCLI(ctx, f.dataDir, "feishu", bin, userSegment, 6*time.Second, nil, args...)
		authURL := extractAllowedAuthURL(out+"\n"+errOut, "feishu.cn", "larksuite.com", "larkoffice.com")
		if authURL != "" {
			return connector.AuthBeginResult{
				Status:       "pending",
				AuthURL:      authURL,
				Instructions: "请使用飞书手机 App 扫码或点击下方授权链接并确认权限，完成后系统会自动同步授权状态。",
				GuideURL:     f.meta.DocsURL,
			}, nil
		}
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
		Status:       "manual_required",
		Instructions: "当前尚未配置平台级飞书 OAuth 应用，个人用户无法直接扫码授权。请联系超级管理员在「管理后台 → 连接器与 CLI 运维」中填写一次平台飞书 App ID / App Secret（或展开下方高级选项填写自建应用凭据）。",
		GuideURL:     f.meta.DocsURL,
	}, nil
}

func (f *FeishuDriver) HandleOAuthCallback(ctx context.Context, cfg connector.ConfigState, authCode, state string) (connector.OAuthCallbackResult, error) {
	if strings.TrimSpace(authCode) == "" {
		return connector.OAuthCallbackResult{}, connector.NewError(400, "missing_oauth_code", "飞书回调缺少授权 code 参数")
	}
	rec, err := f.consumeOAuthState(state)
	if err != nil {
		return connector.OAuthCallbackResult{}, err
	}
	appID, appSecret := rec.AppID, rec.AppSecret
	if appID == "" || appSecret == "" {
		appID, appSecret, _ = f.resolveOAuthSettings(cfg)
	}
	tok, err := f.exchangeAuthorizationCode(ctx, appID, appSecret, strings.TrimSpace(authCode), rec.RedirectURI)
	if err != nil {
		return connector.OAuthCallbackResult{}, err
	}
	tok.AppID = appID
	if name, openID, email, uErr := f.fetchUserInfo(ctx, tok.AccessToken); uErr == nil {
		tok.UserName = name
		tok.OpenID = openID
		tok.Email = email
	}
	if sErr := f.saveUserOAuthToken(rec.UserSegment, tok); sErr != nil {
		return connector.OAuthCallbackResult{}, connector.NewError(500, "storage_error", "保存飞书个人用户授权令牌失败")
	}
	label := firstNonEmptyAny(tok.UserName, tok.Email, tok.OpenID, "feishu-user")
	return connector.OAuthCallbackResult{
		Code:         "feishu",
		AccountLabel: label,
		Message:      "飞书扫码授权成功，您可以关闭此页面返回创作工作台。",
	}, nil
}

func (f *FeishuDriver) validateFeishuEndpoint(rawURL string) error {
	if f.allowLoopbackForTest {
		return nil
	}
	return netguard.ValidateOutboundEndpoint(rawURL)
}

func (f *FeishuDriver) doJSONRequest(ctx context.Context, method, endpoint, bearer string, reqBody any) (map[string]any, int, error) {
	if err := f.validateFeishuEndpoint(endpoint); err != nil {
		return nil, 0, connector.NewError(400, "invalid_endpoint", "飞书接口地址校验失败")
	}
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return nil, 0, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	var parsed map[string]any
	if err := json.Unmarshal(rawResp, &parsed); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("invalid json response (%d): %s", resp.StatusCode, string(rawResp))
	}
	return parsed, resp.StatusCode, nil
}

func extractTokenFields(parsed map[string]any) *feishuOAuthToken {
	src := parsed
	if data, ok := parsed["data"].(map[string]any); ok {
		if firstNonEmptyString(data, "access_token") != "" {
			src = data
		}
	}
	access := firstNonEmptyString(src, "access_token")
	if access == "" {
		return nil
	}
	expiresSec := 7200
	if rawExp, ok := src["expires_in"].(float64); ok && rawExp > 0 {
		expiresSec = int(rawExp)
	}
	return &feishuOAuthToken{
		AccessToken:  access,
		RefreshToken: firstNonEmptyString(src, "refresh_token"),
		OpenID:       firstNonEmptyString(src, "open_id"),
		UserName:     firstNonEmptyString(src, "name"),
		Email:        firstNonEmptyString(src, "email"),
		ExpiresAt:    time.Now().UTC().Add(time.Duration(expiresSec) * time.Second),
		UpdatedAt:    time.Now().UTC(),
	}
}

func feishuResponseCode(parsed map[string]any) int {
	if c, ok := parsed["code"].(float64); ok {
		return int(c)
	}
	return 0
}

func (f *FeishuDriver) exchangeAuthorizationCode(ctx context.Context, appID, appSecret, code, redirectURI string) (*feishuOAuthToken, error) {
	v2Endpoint := strings.TrimRight(f.apiBase, "/") + "/open-apis/authen/v2/oauth/token"
	parsed, status, err := f.doJSONRequest(ctx, http.MethodPost, v2Endpoint, "", map[string]any{
		"grant_type":    "authorization_code",
		"client_id":     appID,
		"client_secret": appSecret,
		"code":          code,
		"redirect_uri":  redirectURI,
	})
	if err == nil && status < 400 && feishuResponseCode(parsed) == 0 {
		if tok := extractTokenFields(parsed); tok != nil {
			return tok, nil
		}
	}
	// Fallback to Feishu v1 app_access_token + authen/v1/oidc/access_token
	appTokEndpoint := strings.TrimRight(f.apiBase, "/") + "/open-apis/auth/v3/app_access_token/internal"
	appParsed, _, appErr := f.doJSONRequest(ctx, http.MethodPost, appTokEndpoint, "", map[string]any{
		"app_id":     appID,
		"app_secret": appSecret,
	})
	if appErr == nil {
		if appToken := firstNonEmptyString(appParsed, "app_access_token"); appToken != "" {
			v1Endpoint := strings.TrimRight(f.apiBase, "/") + "/open-apis/authen/v1/oidc/access_token"
			v1Parsed, v1Status, v1Err := f.doJSONRequest(ctx, http.MethodPost, v1Endpoint, appToken, map[string]any{
				"grant_type": "authorization_code",
				"code":       code,
			})
			if v1Err == nil && v1Status < 400 && feishuResponseCode(v1Parsed) == 0 {
				if tok := extractTokenFields(v1Parsed); tok != nil {
					return tok, nil
				}
			}
		}
	}
	errMsg := firstNonEmptyString(parsed, "error_description", "msg", "error")
	if errMsg == "" && err != nil {
		errMsg = err.Error()
	}
	return nil, connector.NewError(502, "feishu_oauth_failed", fmt.Sprintf("飞书换取用户授权令牌失败: %s", errMsg))
}

func (f *FeishuDriver) refreshOAuthToken(ctx context.Context, appID, appSecret, refreshToken string) (*feishuOAuthToken, error) {
	v2Endpoint := strings.TrimRight(f.apiBase, "/") + "/open-apis/authen/v2/oauth/token"
	parsed, status, err := f.doJSONRequest(ctx, http.MethodPost, v2Endpoint, "", map[string]any{
		"grant_type":    "refresh_token",
		"client_id":     appID,
		"client_secret": appSecret,
		"refresh_token": refreshToken,
	})
	if err != nil || status >= 400 || feishuResponseCode(parsed) != 0 {
		return nil, fmt.Errorf("refresh failed")
	}
	tok := extractTokenFields(parsed)
	if tok == nil {
		return nil, fmt.Errorf("empty refreshed token")
	}
	return tok, nil
}

func (f *FeishuDriver) fetchUserInfo(ctx context.Context, accessToken string) (name, openID, email string, err error) {
	endpoint := strings.TrimRight(f.apiBase, "/") + "/open-apis/authen/v1/user_info"
	parsed, status, reqErr := f.doJSONRequest(ctx, http.MethodGet, endpoint, accessToken, nil)
	if reqErr != nil || status >= 400 {
		return "", "", "", fmt.Errorf("userinfo request failed")
	}
	src := parsed
	if data, ok := parsed["data"].(map[string]any); ok {
		src = data
	}
	return firstNonEmptyString(src, "name", "en_name"), firstNonEmptyString(src, "open_id"), firstNonEmptyString(src, "email"), nil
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
			ExpiresAt:    st.ExpiresAt,
			Message:      "飞书账号授权验证成功",
		}, nil
	}
	return connector.AuthCompleteResult{
		Status:            "pending",
		LoggedIn:          false,
		RetryAfterSeconds: 2,
		Message:           "尚未检测到有效的飞书登录态，请手机扫码或在浏览器确认授权后再试。",
	}, nil
}

func (f *FeishuDriver) Logout(ctx context.Context, userSegment string, cfg connector.ConfigState) error {
	if tokPath, err := f.oauthTokenPath(userSegment); err == nil {
		_ = os.Remove(tokPath)
	}
	bin := f.resolveBin(cfg)
	if bin != "" {
		_, _, _ = runSandboxedCLI(ctx, f.dataDir, "feishu", bin, userSegment, 10*time.Second, nil, "auth", "logout")
	}
	return nil
}

func (f *FeishuDriver) listResourcesViaOpenAPI(ctx context.Context, tok *feishuOAuthToken, q connector.ResourceQuery) (connector.ResourceListResult, error) {
	kind := strings.TrimSpace(q.Kind)
	count := connector.NormalizeCount(q.Count)
	query := strings.TrimSpace(q.Query)

	var parsed map[string]any
	var status int
	var err error
	if kind == "drive" || query == "" {
		endpoint := fmt.Sprintf("%s/open-apis/drive/v1/files?page_size=%d", strings.TrimRight(f.apiBase, "/"), count)
		if strings.TrimSpace(q.Cursor) != "" {
			endpoint += "&page_token=" + url.QueryEscape(strings.TrimSpace(q.Cursor))
		}
		parsed, status, err = f.doJSONRequest(ctx, http.MethodGet, endpoint, tok.AccessToken, nil)
	} else {
		endpoint := strings.TrimRight(f.apiBase, "/") + "/open-apis/suite/docs-api/search/object"
		parsed, status, err = f.doJSONRequest(ctx, http.MethodPost, endpoint, tok.AccessToken, map[string]any{
			"search_key": query,
			"count":      count,
			"offset":     0,
			"docs_types": []string{"docx", "doc", "wiki"},
		})
	}
	if err != nil || status >= 400 || feishuResponseCode(parsed) != 0 {
		msg := firstNonEmptyString(parsed, "msg")
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return connector.ResourceListResult{}, connector.NewError(502, "connector_cli_error", fmt.Sprintf("读取飞书云文档失败: %s", msg))
	}
	dataObj, _ := parsed["data"].(map[string]any)
	var rows []map[string]any
	for _, key := range []string{"docs_entities", "files", "items", "list"} {
		if arr, ok := dataObj[key].([]any); ok {
			rows = anySliceToMaps(arr)
			break
		}
	}
	items := make([]connector.ResourceItem, 0, len(rows))
	for _, row := range rows {
		id := firstNonEmptyString(row, "docs_token", "token", "doc_token", "document_id", "id")
		title := firstNonEmptyString(row, "title", "name", "subject")
		if id == "" && title == "" {
			continue
		}
		items = append(items, connector.ResourceItem{
			ID:        id,
			Kind:      firstNonEmptyString(row, "docs_type", "type", "doc_type", "kind"),
			Title:     title,
			Summary:   firstNonEmptyString(row, "summary", "snippet"),
			SourceURL: firstNonEmptyString(row, "url", "source_url"),
			Author:    firstNonEmptyString(row, "owner_id", "owner_name", "author"),
			UpdatedAt: firstNonEmptyString(row, "modified_time", "updated_at"),
		})
	}
	nextCur := firstNonEmptyString(dataObj, "next_page_token")
	hasMore, _ := dataObj["has_more"].(bool)
	return connector.ResourceListResult{Items: items, NextCursor: nextCur, HasMore: hasMore}, nil
}

func (f *FeishuDriver) readResourceViaOpenAPI(ctx context.Context, tok *feishuOAuthToken, id string) (connector.ResourceContent, error) {
	base := strings.TrimRight(f.apiBase, "/")
	rawEndpoint := fmt.Sprintf("%s/open-apis/docx/v1/documents/%s/raw_content", base, url.PathEscape(id))
	parsed, status, err := f.doJSONRequest(ctx, http.MethodGet, rawEndpoint, tok.AccessToken, nil)
	if err != nil || status >= 400 || feishuResponseCode(parsed) != 0 {
		msg := firstNonEmptyString(parsed, "msg")
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return connector.ResourceContent{}, connector.NewError(502, "connector_cli_error", fmt.Sprintf("读取飞书文档正文失败: %s", msg))
	}
	dataObj, _ := parsed["data"].(map[string]any)
	text := firstNonEmptyString(dataObj, "content", "text", "markdown")
	title := ""
	metaEndpoint := fmt.Sprintf("%s/open-apis/docx/v1/documents/%s", base, url.PathEscape(id))
	if metaParsed, mStatus, mErr := f.doJSONRequest(ctx, http.MethodGet, metaEndpoint, tok.AccessToken, nil); mErr == nil && mStatus < 400 {
		if mData, ok := metaParsed["data"].(map[string]any); ok {
			if docObj, ok := mData["document"].(map[string]any); ok {
				title = firstNonEmptyString(docObj, "title")
			}
		}
	}
	return connector.ResourceContent{
		ID:    id,
		Kind:  "feishu_doc",
		Title: title,
		Text:  text,
	}, nil
}

func (f *FeishuDriver) ListResources(ctx context.Context, userSegment string, cfg connector.ConfigState, q connector.ResourceQuery) (connector.ResourceListResult, error) {
	if tok, ok := f.ensureValidUserOAuthToken(ctx, userSegment, cfg); ok {
		return f.listResourcesViaOpenAPI(ctx, tok, q)
	}
	bin := f.resolveBin(cfg)
	if bin == "" {
		return connector.ResourceListResult{}, connector.NewError(503, "connector_cli_not_installed", "飞书连接器尚未授权或未安装 CLI，请先完成扫码授权")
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
	if tok, ok := f.ensureValidUserOAuthToken(ctx, userSegment, cfg); ok {
		return f.readResourceViaOpenAPI(ctx, tok, id)
	}
	bin := f.resolveBin(cfg)
	if bin == "" {
		return connector.ResourceContent{}, connector.NewError(503, "connector_cli_not_installed", "飞书连接器尚未授权或未安装 CLI")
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
