// Package connectors implements an extensible Driver registry and isolated per-user
// CLI execution sandbox for external creative ecosystem connectors (Douyin, Feishu, XHS).
package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/connectorapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/douyincli"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/nativefs"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

const (
	defaultCLITimeout = 25 * time.Second
	maxCLIOutputBytes = 4 << 20
)

var (
	semverExtractRe = regexp.MustCompile(`\d+\.\d+\.\d+([.-][0-9A-Za-z.-]+)?`)
	httpURLRe       = regexp.MustCompile(`https?://[^\s"'<>]+`)
)

// Registry keeps registered connector drivers in deterministic display order.
type Registry struct {
	mu      sync.RWMutex
	order   []string
	drivers map[string]connectorapp.Driver
}

func NewRegistry() *Registry {
	return &Registry{drivers: map[string]connectorapp.Driver{}}
}

func (r *Registry) Register(driver connectorapp.Driver) {
	if driver == nil {
		return
	}
	code := driver.Meta().Code
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.drivers[code]; !exists {
		r.order = append(r.order, code)
	}
	r.drivers[code] = driver
}

func (r *Registry) List() []connectorapp.Driver {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]connectorapp.Driver, 0, len(r.order))
	for _, code := range r.order {
		if d, ok := r.drivers[code]; ok {
			out = append(out, d)
		}
	}
	return out
}

func (r *Registry) Get(code string) (connectorapp.Driver, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.drivers[code]
	return d, ok
}

// NewDefaultRegistry creates the built-in Connector Hub with Douyin, Feishu, and Xiaohongshu drivers.
func NewDefaultRegistry(dataDir string, douyinRunner *douyincli.Runner, douyinInstaller *douyincli.Installer) *Registry {
	absData, err := filepath.Abs(strings.TrimSpace(dataDir))
	if err != nil || absData == "" {
		absData = filepath.Join(".", "data")
	}
	if douyinRunner == nil {
		douyinRunner = douyincli.NewRunner(absData)
	}
	if douyinInstaller == nil {
		douyinInstaller = douyincli.NewInstaller(absData)
	}
	reg := NewRegistry()
	reg.Register(NewDouyinDriver(douyinRunner, douyinInstaller))
	reg.Register(NewFeishuDriver(absData))
	reg.Register(NewXHSDriver(absData))
	return reg
}

func mergeEnv(base []string, overrides map[string]string) []string {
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

func connectorSandboxDirs(dataDir, code, userSegment string) (rootDir, homeDir, cfgDir, cacheDir, userDir string, err error) {
	rootDir = filepath.Join(dataDir, "connectors", code)
	homeDir = filepath.Join(rootDir, "home")
	cfgDir = filepath.Join(rootDir, "config")
	cacheDir = filepath.Join(rootDir, "cache")
	for _, d := range []string{rootDir, homeDir, cfgDir, cacheDir} {
		if e := nativefs.EnsurePrivateDirectory(d); e != nil {
			return "", "", "", "", "", e
		}
	}
	if userSegment != "" {
		safe := connector.SanitizeUserSegment(userSegment)
		userDir = filepath.Join(rootDir, "users", safe)
		for _, sub := range []string{userDir, filepath.Join(userDir, "config"), filepath.Join(userDir, "cache"), filepath.Join(userDir, "data")} {
			if e := nativefs.EnsurePrivateDirectory(sub); e != nil {
				return "", "", "", "", "", e
			}
		}
		homeDir = userDir
		cfgDir = filepath.Join(userDir, "config")
		cacheDir = filepath.Join(userDir, "cache")
	}
	return rootDir, homeDir, cfgDir, cacheDir, userDir, nil
}

func runSandboxedCLI(
	ctx context.Context,
	dataDir, code, bin, userSegment string,
	timeout time.Duration,
	extraEnv map[string]string,
	args ...string,
) (stdoutText string, stderrText string, exitErr error) {
	if timeout <= 0 {
		timeout = defaultCLITimeout
	}
	_, homeDir, cfgDir, cacheDir, userDir, err := connectorSandboxDirs(dataDir, code, userSegment)
	if err != nil {
		return "", "", connector.NewError(500, "storage_error", "无法初始化连接器隔离运行目录")
	}
	dataSub := filepath.Join(homeDir, "data")
	if userDir != "" {
		dataSub = filepath.Join(userDir, "data")
	}
	_ = nativefs.EnsurePrivateDirectory(dataSub)

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// #nosec G204 -- bin is validated from config/install directory and args are discrete flags
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.Dir = homeDir
	overrides := map[string]string{
		"HOME":            homeDir,
		"XDG_CONFIG_HOME": cfgDir,
		"XDG_CACHE_HOME":  cacheDir,
		"XDG_DATA_HOME":   dataSub,
	}
	if runtime.GOOS == "windows" {
		overrides["USERPROFILE"] = homeDir
		overrides["APPDATA"] = cfgDir
		overrides["LOCALAPPDATA"] = cacheDir
	}
	for k, v := range extraEnv {
		overrides[k] = v
	}
	cmd.Env = mergeEnv(os.Environ(), overrides)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	out := stdout.Bytes()
	if len(out) > maxCLIOutputBytes {
		out = out[:maxCLIOutputBytes]
	}
	errBytes := stderr.Bytes()
	if len(errBytes) > maxCLIOutputBytes {
		errBytes = errBytes[:maxCLIOutputBytes]
	}
	return strings.TrimSpace(string(out)), strings.TrimSpace(string(errBytes)), err
}

func extractAllowedAuthURL(raw string, allowedHosts ...string) string {
	candidates := httpURLRe.FindAllString(raw, -1)
	for _, cand := range candidates {
		cleaned := strings.TrimRight(cand, ".,);:]'\"")
		parsed, err := url.Parse(cleaned)
		if err != nil || !strings.EqualFold(parsed.Scheme, "https") {
			continue
		}
		host := strings.ToLower(parsed.Hostname())
		if host == "" {
			continue
		}
		for _, allowed := range allowedHosts {
			a := strings.ToLower(strings.TrimSpace(allowed))
			if a == "" {
				continue
			}
			if host == a || strings.HasSuffix(host, "."+a) {
				return cleaned
			}
		}
	}
	return ""
}

func probeVersionString(ctx context.Context, dataDir, code, bin string) string {
	out, _, err := runSandboxedCLI(ctx, dataDir, code, bin, "", 8*time.Second, nil, "--version")
	if err != nil && out == "" {
		return ""
	}
	return parseSemver(out)
}

func parseSemver(raw string) string {
	return semverExtractRe.FindString(strings.TrimSpace(raw))
}

func fetchJSONVersionField(ctx context.Context, endpoint string, extract func(map[string]any) string) string {
	if err := netguard.ValidateOutboundEndpoint(endpoint); err != nil {
		return ""
	}
	cCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ""
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return ""
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		return ""
	}
	return parseSemver(extract(payload))
}

func resolveBinaryFromCandidates(override, envKey string, localCandidates []string, pathNames ...string) string {
	if ov := strings.TrimSpace(override); ov != "" {
		if info, err := os.Stat(ov); err == nil && !info.IsDir() {
			return ov
		}
	}
	if envKey != "" {
		if envBin := strings.TrimSpace(os.Getenv(envKey)); envBin != "" {
			if info, err := os.Stat(envBin); err == nil && !info.IsDir() {
				return envBin
			}
		}
	}
	for _, cand := range localCandidates {
		if cand == "" {
			continue
		}
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	}
	for _, name := range pathNames {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func firstNonEmptyString(row map[string]any, keys ...string) string {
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

func extractRowsFromAny(raw string) []map[string]any {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var list []map[string]any
		if json.Unmarshal([]byte(trimmed), &list) == nil {
			return list
		}
	}
	var obj map[string]any
	if json.Unmarshal([]byte(trimmed), &obj) != nil {
		return nil
	}
	if dataObj, ok := obj["data"].(map[string]any); ok {
		obj = dataObj
	} else if dataList, ok := obj["data"].([]any); ok {
		return anySliceToMaps(dataList)
	}
	for _, key := range []string{"items", "list", "notes", "docs", "files", "results"} {
		if arr, ok := obj[key].([]any); ok {
			return anySliceToMaps(arr)
		}
	}
	return nil
}

func anySliceToMaps(arr []any) []map[string]any {
	out := make([]map[string]any, 0, len(arr))
	for _, item := range arr {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}
