// Package deployconfig owns the private, restart-applied backend configuration.
package deployconfig

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/adcwb/ai-creative-studio/backend/internal/platform/nativefs"
)

//go:embed schema.env
var schema string

var ErrConflict = errors.New("configuration version conflict")
var ErrInput = errors.New("invalid backend configuration")

type Field struct {
	Key        string `json:"key"`
	Group      string `json:"group"`
	Secret     bool   `json:"secret"`
	ReadOnly   bool   `json:"read_only"`
	Value      string `json:"value"`
	Configured bool   `json:"configured"`
	Source     string `json:"source"`
	Pending    bool   `json:"pending"`
}
type Report struct {
	BuildRevision   string  `json:"build_revision,omitempty"`
	Version         string  `json:"version"`
	Fields          []Field `json:"fields"`
	RestartRequired bool    `json:"restart_required"`
}
type Store struct {
	mu     sync.Mutex
	path   string
	active map[string]string
	base   map[string]string
}

var beforeLoad map[string]string

func definitions() []Field {
	var out []Field
	for _, line := range strings.Split(schema, "\n") {
		key, _, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.HasPrefix(key, "#") {
			continue
		}
		group := "service"
		switch {
		case strings.HasPrefix(key, "AUTH_") || strings.HasPrefix(key, "OIDC_"):
			group = "authentication"
		case strings.HasPrefix(key, "BLOB_S3_") || key == "DATABASE_URL" || key == "PG_MAX_CONNS":
			group = "storage"
		case strings.HasPrefix(key, "TRACE_"):
			group = "tracing"
		case strings.HasPrefix(key, "STUDIO_KEK_") || strings.HasPrefix(key, "MODEL_CONFIG_KEK_"):
			group = "security"
		}
		secret := strings.Contains(key, "SECRET") || strings.Contains(key, "ACCESS_KEY") || strings.Contains(key, "TOKEN") || key == "DATABASE_URL" || key == "STUDIO_KEK_BASE64" || key == "MODEL_CONFIG_KEK_BASE64"
		readOnly := key == "STUDIO_CONFIG_FILE" || strings.HasPrefix(key, "STUDIO_KEK_") || strings.HasPrefix(key, "MODEL_CONFIG_KEK_")
		out = append(out, Field{Key: key, Group: group, Secret: secret, ReadOnly: readOnly})
	}
	return out
}

func Path() string {
	if p := os.Getenv("STUDIO_CONFIG_FILE"); p != "" {
		return p
	}
	return filepath.Join(".", "backend-config.json")
}

func read(path string) (map[string]string, string, error) {
	if err := nativefs.CheckPrivateFile(path); err != nil {
		return nil, "", err
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		raw = []byte("{}")
		err = nil
	}
	if err != nil {
		return nil, "", err
	}
	if len(raw) > 256<<10 {
		return nil, "", ErrInput
	}
	values := map[string]string{}
	if json.Unmarshal(raw, &values) != nil || values == nil {
		return nil, "", ErrInput
	}
	allowed := map[string]Field{}
	for _, f := range definitions() {
		allowed[f.Key] = f
	}
	for k, v := range values {
		f, ok := allowed[k]
		if !ok || f.ReadOnly || !validValue(k, v) {
			return nil, "", ErrInput
		}
	}
	hash := sha256.Sum256(raw)
	return values, hex.EncodeToString(hash[:]), nil
}

func validDomainList(value string) bool {
	parts := strings.Split(value, ",")
	if len(parts) > 64 {
		return false
	}
	for _, part := range parts {
		d := strings.TrimSpace(part)
		if d == "" || strings.ContainsAny(d, " \t@/?#:\\") || strings.HasPrefix(d, ".") || strings.HasSuffix(d, ".") || !strings.Contains(d, ".") {
			return false
		}
		for _, r := range d {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-') {
				return false
			}
		}
	}
	return true
}

func validCIDRList(value string) bool {
	parts := strings.Split(value, ",")
	if len(parts) > 32 {
		return false
	}
	for _, part := range parts {
		if _, _, err := net.ParseCIDR(strings.TrimSpace(part)); err != nil {
			return false
		}
	}
	return true
}

func validValue(key, value string) bool {
	if len(value) > 8192 || strings.ContainsAny(value, "\x00\r\n") {
		return false
	}
	if value != "" {
		switch key {
		case "AUTH_ALLOWED_ORIGINS":
			_, err := TrustedOrigins("", strings.Split(value, ","))
			return err == nil
		case "AUTH_ALLOWED_EMAIL_DOMAINS":
			return validDomainList(value)
		case "AUTH_TRUSTED_PROXY_CIDRS":
			return validCIDRList(value)
		case "PG_MAX_CONNS":
			n, err := strconv.Atoi(value)
			return err == nil && n >= 1 && n <= 256
		case "WORKER_CONCURRENCY":
			n, err := strconv.Atoi(value)
			return err == nil && n >= 1 && n <= 16
		case "TRACE_MODE":
			return value == "off" || value == "json"
		case "HTTP_ADDR", "METRICS_ADDR":
			_, port, err := net.SplitHostPort(value)
			n, e := strconv.Atoi(port)
			return err == nil && e == nil && n > 0 && n <= 65535
		case "FRONTEND_ORIGIN":
			_, err := CanonicalOrigin(value)
			return err == nil
		case "OIDC_ISSUER", "OIDC_REDIRECT_URL":
			u, err := url.Parse(value)
			return err == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http") && u.User == nil
		case "AUTH_ALLOW_REGISTRATION", "AUTH_COOKIE_SECURE", "BLOB_S3_ALLOW_LOOPBACK_HTTP", "BLOB_S3_USE_PATH_STYLE":
			return value == "true" || value == "false"
		case "DOUYIN_CLI_BIN", "FEISHU_CLI_BIN", "XHS_CLI_BIN":
			return !strings.ContainsAny(value, ";|&$<>\"'")
		}
	}
	return true
}

// Load applies the managed file before any service is initialized.
// Encryption keys and file location remain deployment-owned.
func Load() error {
	values, _, err := read(Path())
	if err != nil {
		return err
	}
	beforeLoad = map[string]string{}
	for _, f := range definitions() {
		beforeLoad[f.Key] = os.Getenv(f.Key)
	}
	for k, v := range values {
		if err = os.Setenv(k, v); err != nil {
			return err
		}
	}
	return nil
}

func Open() (*Store, error) {
	if _, _, err := read(Path()); err != nil {
		return nil, err
	}
	s := &Store{path: Path(), active: map[string]string{}, base: map[string]string{}}
	for _, f := range definitions() {
		s.active[f.Key] = os.Getenv(f.Key)
	}
	for k, v := range s.active {
		s.base[k] = v
	}
	for k, v := range beforeLoad {
		s.base[k] = v
	}
	return s, nil
}

func (s *Store) Report() (Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.report()
}

func (s *Store) report() (Report, error) {
	values, version, err := read(s.path)
	if err != nil {
		return Report{}, err
	}
	out := Report{Version: version, Fields: definitions()}
	for i := range out.Fields {
		f := &out.Fields[i]
		value, ok := values[f.Key]
		f.Source = "environment"
		if ok {
			f.Source = "file"
		} else {
			value = s.base[f.Key]
		}
		// A URL may embed credentials even when its variable name is harmless.
		if u, e := url.Parse(value); e == nil && u.Host != "" && (u.User != nil || u.RawQuery != "") {
			f.Secret = true
		}
		f.Configured = value != ""
		f.Pending = value != s.active[f.Key]
		out.RestartRequired = out.RestartRequired || f.Pending
		if !f.Secret {
			f.Value = value
		}
	}
	return out, nil
}

// Save is a patch: omitted values remain untouched. Null removes the file override.
// Reports never contain sensitive values.
func (s *Store) Save(expected string, changes map[string]*string) (Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	values, version, err := read(s.path)
	if err != nil {
		return Report{}, err
	}
	if version != expected {
		return Report{}, ErrConflict
	}
	allowed := map[string]Field{}
	for _, f := range definitions() {
		allowed[f.Key] = f
	}
	for k, v := range changes {
		f, ok := allowed[k]
		if !ok || f.ReadOnly || v != nil && !validValue(k, *v) {
			return Report{}, ErrInput
		}
		if v == nil {
			delete(values, k)
		} else {
			values[k] = *v
		}
	}
	if err = nativefs.EnsurePrivateDirectory(filepath.Dir(s.path)); err != nil {
		return Report{}, err
	}
	raw, err := json.MarshalIndent(values, "", "  ")
	if len(raw) > 256<<10 {
		return Report{}, ErrInput
	}
	if err != nil {
		return Report{}, err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".backend-config-*")
	if err != nil {
		return Report{}, err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(raw)
	}
	if err == nil {
		err = nativefs.SyncFile(f)
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = nativefs.Rename(name, s.path)
	}
	if err == nil {
		err = syncDirectory(filepath.Dir(s.path))
	}
	if err != nil {
		return Report{}, err
	}
	return s.report()
}

// A synced temporary file alone does not make its directory entry durable.
func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return nativefs.SyncFile(dir)
}
