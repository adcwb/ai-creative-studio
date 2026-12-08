// Package douyincli integrates the official douyin-open-cli binary with per-user auth
// isolation and SHA-256 verified official binary installation.
package douyincli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/douyin"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/nativefs"
)

const (
	defaultGuideURL   = "https://lf3-cdn-tos.draftstatic.com/obj/ies-hotsoon-draft/microapp/86028a46-aa98-44d8-96eb-7b6add11cbe9.html"
	maxQRImageBytes   = 2 << 20
	cliTimeout        = 25 * time.Second
	maxStdoutBytes    = 4 << 20
	defaultBinaryName = "douyin-open-cli"
)

type Runner struct {
	dataDir string
}

func NewRunner(dataDir string) *Runner {
	abs, err := filepath.Abs(strings.TrimSpace(dataDir))
	if err != nil || abs == "" {
		abs = filepath.Join(".", "data")
	}
	return &Runner{dataDir: abs}
}

func binaryFileName() string {
	if runtime.GOOS == "windows" {
		return defaultBinaryName + ".exe"
	}
	return defaultBinaryName
}

func (r *Runner) managedBinPath() string {
	return filepath.Join(r.dataDir, "bin", binaryFileName())
}

func (r *Runner) configDir() string {
	return filepath.Join(r.dataDir, "douyin-config")
}

func (r *Runner) skillFilePath() string {
	return filepath.Join(r.configDir(), "SKILL.md")
}

func (r *Runner) resolveBinary() string {
	if envBin := strings.TrimSpace(os.Getenv("DOUYIN_CLI_BIN")); envBin != "" {
		if info, err := os.Stat(envBin); err == nil && !info.IsDir() {
			return envBin
		}
	}
	managed := r.managedBinPath()
	if info, err := os.Stat(managed); err == nil && !info.IsDir() {
		return managed
	}
	if runtime.GOOS == "windows" {
		if localApp := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localApp != "" {
			candidate := filepath.Join(localApp, "douyin-open-cli", "bin", "douyin-open-cli.exe")
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate
			}
		}
	} else if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidate := filepath.Join(home, ".local", "bin", "douyin-open-cli")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	if p, err := exec.LookPath(defaultBinaryName); err == nil {
		return p
	}
	return ""
}

func (r *Runner) resolveSkillPath() (bool, string) {
	p := r.skillFilePath()
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		return true, p
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidate := filepath.Join(home, ".agents", "skills", "douyin-open-cli", "SKILL.md")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return true, candidate
		}
	}
	return false, ""
}

func (r *Runner) userAuthDir(userSegment string) (string, error) {
	safe := douyin.SanitizeUserSegment(userSegment)
	dir := filepath.Join(r.dataDir, "douyin-auth", safe)
	if err := nativefs.EnsurePrivateDirectory(dir); err != nil {
		return "", err
	}
	return dir, nil
}

func withEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, entry := range base {
		k, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if _, replaced := overrides[k]; replaced {
			continue
		}
		out = append(out, entry)
	}
	keys := make([]string, 0, len(overrides))
	for k := range overrides {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, k+"="+overrides[k])
	}
	return out
}

func (r *Runner) runCLI(ctx context.Context, userSegment string, args ...string) ([]byte, error) {
	bin := r.resolveBinary()
	if bin == "" {
		return nil, douyin.NewError(503, "douyin_cli_not_installed", "尚未安装 douyin-open-cli 二进制文件")
	}
	cfgDir := r.configDir()
	_ = nativefs.EnsurePrivateDirectory(cfgDir)

	runCtx, cancel := context.WithTimeout(ctx, cliTimeout)
	defer cancel()

	// #nosec G204 -- binary path resolved from vetted config/install locations and arguments are discrete flags
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.Dir = cfgDir
	overrides := map[string]string{
		"METRICS_LOG_LEVEL":          "none",
		"DOUYIN_OPEN_CLI_TELEMETRY":  "0",
		"DOUYIN_OPEN_CLI_CONFIG_DIR": cfgDir,
	}
	if runtime.GOOS != "windows" {
		homeDir := filepath.Join(r.dataDir, "douyin-home")
		cacheDir := filepath.Join(r.dataDir, "douyin-cache")
		dataSubDir := filepath.Join(r.dataDir, "douyin-data")
		_ = nativefs.EnsurePrivateDirectory(homeDir)
		_ = nativefs.EnsurePrivateDirectory(cacheDir)
		_ = nativefs.EnsurePrivateDirectory(dataSubDir)
		overrides["HOME"] = homeDir
		overrides["XDG_CONFIG_HOME"] = cfgDir
		overrides["XDG_CACHE_HOME"] = cacheDir
		overrides["XDG_DATA_HOME"] = dataSubDir
	}
	if userSegment != "" {
		authDir, err := r.userAuthDir(userSegment)
		if err != nil {
			return nil, douyin.NewError(500, "storage_error", "无法创建抖音授权隔离目录")
		}
		overrides["DOUYIN_OPEN_CLI_AUTH_DIR"] = authDir
	}
	cmd.Env = withEnv(os.Environ(), overrides)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := bytes.TrimSpace(stdout.Bytes())
	if len(out) > maxStdoutBytes {
		out = out[:maxStdoutBytes]
	}
	// Official CLI returns structured JSON on stdout even when exit code != 0; preserve JSON when valid.
	if len(out) > 0 && (out[0] == '{' || out[0] == '[') {
		return out, nil
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, douyin.NewError(502, "douyin_cli_error", fmt.Sprintf("抖音 CLI 执行异常: %s", msg))
	}
	return out, nil
}

var writeVideoSubcmdPattern = regexp.MustCompile(`(?im)^\s+(publish|upload)\b`)

func hasWriteVideoSubcommand(helpOut []byte) bool {
	return writeVideoSubcmdPattern.Match(helpOut)
}

func (r *Runner) BinaryStatus(ctx context.Context) (bool, string, string, bool, string, bool) {
	bin := r.resolveBinary()
	if bin == "" {
		skillOK, skillPath := r.resolveSkillPath()
		return false, "", "", skillOK, skillPath, false
	}
	skillOK, skillPath := r.resolveSkillPath()

	var ver string
	if out, err := r.runCLI(ctx, "", "--version"); err == nil {
		ver = parseVersionOutput(out)
	}
	writeReady := false
	if helpOut, err := r.runCLI(ctx, "", "video", "--help"); err == nil {
		writeReady = hasWriteVideoSubcommand(helpOut)
	}
	return true, bin, ver, skillOK, skillPath, writeReady
}

func parseVersionOutput(out []byte) string {
	var envelope struct {
		Version string `json:"version"`
		Data    struct {
			Version string `json:"version"`
		} `json:"data"`
	}
	if json.Unmarshal(out, &envelope) == nil {
		if v := strings.TrimSpace(envelope.Data.Version); v != "" {
			return v
		}
		if v := strings.TrimSpace(envelope.Version); v != "" {
			return v
		}
	}
	text := strings.TrimSpace(string(out))
	fields := strings.Fields(text)
	for _, f := range fields {
		clean := strings.TrimPrefix(f, "v")
		if len(clean) >= 3 && clean[0] >= '0' && clean[0] <= '9' && strings.Contains(clean, ".") {
			return clean
		}
	}
	return text
}

type cliEnvelope struct {
	OK    *bool           `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		LogID   string `json:"log_id"`
	} `json:"error"`
}

func decodeEnvelope(raw []byte) (cliEnvelope, error) {
	var env cliEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return env, fmt.Errorf("解析 douyin-open-cli 输出失败: %w", err)
	}
	return env, nil
}

func envelopeErrMessage(env cliEnvelope, fallback string) string {
	if env.Error != nil && strings.TrimSpace(env.Error.Message) != "" {
		if env.Error.LogID != "" {
			return fmt.Sprintf("%s: %s (LogID: %s)", fallback, env.Error.Message, env.Error.LogID)
		}
		return fmt.Sprintf("%s: %s", fallback, env.Error.Message)
	}
	return fallback
}

func parseOptionalTime(raw string) *time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if ts, err := strconv.ParseInt(s, 10, 64); err == nil && ts > 0 {
		if ts > 1e12 {
			t := time.UnixMilli(ts).UTC()
			return &t
		}
		t := time.Unix(ts, 0).UTC()
		return &t
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			u := t.UTC()
			return &u
		}
	}
	return nil
}

func (r *Runner) AuthStatus(ctx context.Context, userSegment string) (douyin.StatusReport, error) {
	raw, err := r.runCLI(ctx, userSegment, "auth", "status", "--output", "json")
	if err != nil {
		return douyin.StatusReport{}, err
	}
	env, err := decodeEnvelope(raw)
	if err != nil {
		return douyin.StatusReport{}, douyin.NewError(502, "douyin_cli_parse_error", err.Error())
	}
	var payload struct {
		LoggedIn              bool   `json:"logged_in"`
		CredentialStatus      string `json:"credential_status"`
		OpenID                string `json:"open_id"`
		ExpiresAt             string `json:"expires_at"`
		TokenExpired          bool   `json:"token_expired"`
		ReauthorizationNeeded bool   `json:"reauthorization_required"`
		Message               string `json:"message"`
	}
	_ = json.Unmarshal(env.Data, &payload)
	if !payload.LoggedIn {
		_ = json.Unmarshal(raw, &payload)
	}
	status := payload.CredentialStatus
	if status == "" {
		if payload.LoggedIn {
			status = "valid"
		} else if payload.TokenExpired {
			status = "expired"
		} else {
			status = "unauthenticated"
		}
	}
	return douyin.StatusReport{
		LoggedIn:         payload.LoggedIn,
		CredentialStatus: status,
		OpenID:           payload.OpenID,
		ExpiresAt:        parseOptionalTime(payload.ExpiresAt),
		Message:          payload.Message,
	}, nil
}

func (r *Runner) BeginAuth(ctx context.Context, userSegment string, force bool) (douyin.AuthBeginResult, error) {
	args := []string{"auth", "login", "--begin", "--output", "json"}
	if force {
		args = append(args, "--force")
	}
	raw, err := r.runCLI(ctx, userSegment, args...)
	if err != nil {
		return douyin.AuthBeginResult{}, err
	}
	env, err := decodeEnvelope(raw)
	if err != nil {
		return douyin.AuthBeginResult{}, douyin.NewError(502, "douyin_cli_parse_error", err.Error())
	}
	if env.OK != nil && !*env.OK && env.Error != nil {
		return douyin.AuthBeginResult{}, douyin.NewError(502, "douyin_auth_failed", envelopeErrMessage(env, "发起抖音扫码登录失败"))
	}
	var payload struct {
		Status      string `json:"status"`
		QRImagePath string `json:"qr_image_path"`
		QRPath      string `json:"qr_path"`
		ExpiresAt   string `json:"expires_at"`
		OpenID      string `json:"open_id"`
		LoggedIn    bool   `json:"logged_in"`
	}
	_ = json.Unmarshal(env.Data, &payload)
	if payload.QRImagePath == "" && payload.QRPath == "" && !payload.LoggedIn {
		_ = json.Unmarshal(raw, &payload)
	}
	if payload.QRImagePath == "" && payload.QRPath != "" {
		payload.QRImagePath = payload.QRPath
	}
	status := payload.Status
	if status == "" {
		if payload.LoggedIn || payload.OpenID != "" {
			status = "success"
		} else if payload.QRImagePath != "" {
			status = "pending"
		}
	}
	res := douyin.AuthBeginResult{
		Status:       status,
		ExpiresAt:    parseOptionalTime(payload.ExpiresAt),
		OpenID:       payload.OpenID,
		GuideURL:     defaultGuideURL,
		Instructions: "请用抖音「扫一扫」扫描下方二维码，完成登录。在使用前请阅读 CLI 使用说明并知悉可能风险，完成后点击「完成扫码，核对状态」。",
	}
	if payload.QRImagePath != "" {
		dataURI, readErr := encodeQRImageAsDataURI(payload.QRImagePath)
		if readErr != nil {
			return douyin.AuthBeginResult{}, douyin.NewError(500, "douyin_qr_read_failed", readErr.Error())
		}
		res.QRDataURI = dataURI
	}
	return res, nil
}

func encodeQRImageAsDataURI(qrPath string) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(qrPath))
	if clean == "" {
		return "", errors.New("二维码路径为空")
	}
	data, err := os.ReadFile(clean)
	if err != nil {
		return "", fmt.Errorf("读取抖音二维码图片失败: %w", err)
	}
	if len(data) == 0 || len(data) > maxQRImageBytes {
		return "", errors.New("抖音二维码图片体积无效")
	}
	ct := http.DetectContentType(data)
	if ct != "image/png" && ct != "image/jpeg" && ct != "image/webp" {
		return "", fmt.Errorf("不支持的二维码图片格式: %s", ct)
	}
	return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func (r *Runner) CompleteAuth(ctx context.Context, userSegment string) (douyin.AuthCompleteResult, error) {
	raw, err := r.runCLI(ctx, userSegment, "auth", "login", "--complete", "--output", "json")
	if err != nil {
		return douyin.AuthCompleteResult{}, err
	}
	env, err := decodeEnvelope(raw)
	if err != nil {
		return douyin.AuthCompleteResult{}, douyin.NewError(502, "douyin_cli_parse_error", err.Error())
	}
	var payload struct {
		Status            string `json:"status"`
		LoggedIn          bool   `json:"logged_in"`
		OpenID            string `json:"open_id"`
		ExpiresAt         string `json:"expires_at"`
		RetryAfterSeconds int    `json:"retry_after_seconds"`
		Message           string `json:"message"`
	}
	_ = json.Unmarshal(env.Data, &payload)
	if env.OK != nil && !*env.OK && payload.Status != "pending" && env.Error != nil {
		return douyin.AuthCompleteResult{}, douyin.NewError(502, "douyin_auth_failed", envelopeErrMessage(env, "确认抖音登录状态失败"))
	}
	loggedIn := payload.LoggedIn || payload.Status == "success" || payload.Status == "authorized"
	return douyin.AuthCompleteResult{
		Status:            payload.Status,
		LoggedIn:          loggedIn,
		OpenID:            payload.OpenID,
		ExpiresAt:         parseOptionalTime(payload.ExpiresAt),
		RetryAfterSeconds: payload.RetryAfterSeconds,
		Message:           payload.Message,
	}, nil
}

func (r *Runner) Logout(ctx context.Context, userSegment string) error {
	raw, err := r.runCLI(ctx, userSegment, "auth", "logout", "--output", "json")
	if err != nil {
		return err
	}
	env, err := decodeEnvelope(raw)
	if err != nil {
		return douyin.NewError(502, "douyin_cli_parse_error", err.Error())
	}
	if env.OK != nil && !*env.OK && env.Error != nil {
		return douyin.NewError(502, "douyin_logout_failed", envelopeErrMessage(env, "退出抖音登录失败"))
	}
	return nil
}

func (r *Runner) ListVideos(ctx context.Context, userSegment string, count int, cursor int64) (douyin.VideoListResult, error) {
	args := []string{"video", "list", "--count", strconv.Itoa(count), "--output", "json"}
	if cursor > 0 {
		args = append(args, "--max-time", strconv.FormatInt(cursor, 10))
	}
	return r.runVideoListCommand(ctx, userSegment, args)
}

func (r *Runner) ListFavorites(ctx context.Context, userSegment string, count int, cursor int64) (douyin.VideoListResult, error) {
	args := []string{"user", "favorites", "--count", strconv.Itoa(count), "--output", "json"}
	if cursor > 0 {
		args = append(args, "--max-time", strconv.FormatInt(cursor, 10))
	}
	return r.runVideoListCommand(ctx, userSegment, args)
}

func (r *Runner) runVideoListCommand(ctx context.Context, userSegment string, args []string) (douyin.VideoListResult, error) {
	raw, err := r.runCLI(ctx, userSegment, args...)
	if err != nil {
		return douyin.VideoListResult{}, err
	}
	env, err := decodeEnvelope(raw)
	if err != nil {
		return douyin.VideoListResult{}, douyin.NewError(502, "douyin_cli_parse_error", err.Error())
	}
	if env.OK != nil && !*env.OK && env.Error != nil {
		code := "douyin_api_error"
		status := 502
		if env.Error.Code == "AUTH_REQUIRED" {
			code = "douyin_auth_required"
			status = 401
		}
		return douyin.VideoListResult{}, douyin.NewError(status, code, envelopeErrMessage(env, "查询抖音作品列表失败"))
	}
	var payload struct {
		List    []map[string]any `json:"list"`
		Items   []map[string]any `json:"items"`
		Cursor  int64            `json:"cursor"`
		HasMore bool             `json:"has_more"`
	}
	_ = json.Unmarshal(env.Data, &payload)
	rows := payload.Items
	if len(rows) == 0 {
		rows = payload.List
	}
	items := make([]douyin.VideoItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, mapRawVideoItem(row))
	}
	return douyin.VideoListResult{
		Items:   items,
		Cursor:  payload.Cursor,
		HasMore: payload.HasMore,
	}, nil
}

func mapRawVideoItem(row map[string]any) douyin.VideoItem {
	str := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := row[k]; ok && v != nil {
				s := strings.TrimSpace(fmt.Sprint(v))
				if s != "" && s != "<nil>" {
					return s
				}
			}
		}
		return ""
	}
	num := func(keys ...string) int64 {
		for _, k := range keys {
			if v, ok := row[k]; ok && v != nil {
				switch n := v.(type) {
				case float64:
					return int64(n)
				case int64:
					return n
				case string:
					if p, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64); err == nil {
						return p
					}
				}
			}
		}
		return 0
	}
	item := douyin.VideoItem{
		ItemID:          str("item_id", "ItemID", "id", "aweme_id"),
		Title:           str("title", "Title", "desc", "caption"),
		CoverURL:        str("cover", "cover_url", "CoverURL"),
		ShareURL:        str("share_url", "ShareURL"),
		CreateTime:      num("create_time", "CreateTime"),
		HighQualityText: str("high_quality_text", "HighQualityText"),
		MediaType:       str("media_type", "MediaType"),
	}
	if stats, ok := row["statistics"].(map[string]any); ok {
		if v, ok := stats["play_count"].(float64); ok {
			item.PlayCount = int64(v)
		}
		if v, ok := stats["digg_count"].(float64); ok {
			item.DiggCount = int64(v)
		}
		if v, ok := stats["comment_count"].(float64); ok {
			item.CommentCount = int64(v)
		}
		if v, ok := stats["share_count"].(float64); ok {
			item.ShareCount = int64(v)
		}
	} else {
		item.PlayCount = num("play_count", "PlayCount")
		item.DiggCount = num("digg_count", "DiggCount")
		item.CommentCount = num("comment_count", "CommentCount")
		item.ShareCount = num("share_count", "ShareCount")
	}
	return item
}

func (r *Runner) ExtractVideoText(ctx context.Context, userSegment string, itemID string) (douyin.VideoTextResult, error) {
	payloadBytes, err := json.Marshal(map[string]string{"item_id": itemID})
	if err != nil {
		return douyin.VideoTextResult{}, err
	}
	raw, err := r.runCLI(ctx, userSegment, "video", "text", "--data", string(payloadBytes), "--output", "json")
	if err != nil {
		return douyin.VideoTextResult{}, err
	}
	env, err := decodeEnvelope(raw)
	if err != nil {
		return douyin.VideoTextResult{}, douyin.NewError(502, "douyin_cli_parse_error", err.Error())
	}
	if env.OK != nil && !*env.OK && env.Error != nil {
		code := "douyin_api_error"
		status := 502
		if env.Error.Code == "AUTH_REQUIRED" {
			code = "douyin_auth_required"
			status = 401
		}
		return douyin.VideoTextResult{}, douyin.NewError(status, code, envelopeErrMessage(env, "提取抖音视频文案失败"))
	}
	var payload struct {
		ItemID          string `json:"item_id"`
		HighQualityText string `json:"high_quality_text"`
		Text            string `json:"text"`
	}
	_ = json.Unmarshal(env.Data, &payload)
	txt := strings.TrimSpace(payload.HighQualityText)
	if txt == "" {
		txt = strings.TrimSpace(payload.Text)
	}
	resID := strings.TrimSpace(payload.ItemID)
	if resID == "" {
		resID = itemID
	}
	logID := ""
	if env.Error != nil {
		logID = env.Error.LogID
	}
	return douyin.VideoTextResult{
		ItemID:          resID,
		HighQualityText: txt,
		LogID:           logID,
	}, nil
}
