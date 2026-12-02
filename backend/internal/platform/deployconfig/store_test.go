package deployconfig

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/platform/nativefs"
)

func configStore(t *testing.T) *Store {
	t.Helper()
	privDir := filepath.Join(t.TempDir(), "cfg")
	if err := nativefs.EnsurePrivateDirectory(privDir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STUDIO_CONFIG_FILE", filepath.Join(privDir, "backend-config.json"))
	s, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func pointer(v string) *string { return &v }

func findField(t *testing.T, r Report, key string) Field {
	t.Helper()
	for _, f := range r.Fields {
		if f.Key == key {
			return f
		}
	}
	t.Fatal("missing field", key)
	return Field{}
}

func TestPatchRedactionCASAndRestore(t *testing.T) {
	t.Setenv("FRONTEND_ORIGIN", "https://environment.example")
	s := configStore(t)
	initial, err := s.Report()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.Save(initial.Version, map[string]*string{
		"DATABASE_URL":    pointer("postgres://synthetic:password@localhost/db"),
		"FRONTEND_ORIGIN": pointer("https://configured.example"),
	})
	if err != nil || !saved.RestartRequired {
		t.Fatal("save failed", err)
	}
	info, err := os.Stat(s.path)
	if err != nil || !info.Mode().IsRegular() || !nativefs.Private(s.path) {
		t.Fatal("configuration file is not private", err)
	}
	raw, _ := json.Marshal(saved)
	if strings.Contains(string(raw), "synthetic:password") {
		t.Fatal("report leaked password")
	}
	if !findField(t, saved, "DATABASE_URL").Configured || findField(t, saved, "DATABASE_URL").Value != "" {
		t.Fatal("incorrect secret report")
	}
	if os.Getenv("FRONTEND_ORIGIN") != "https://environment.example" {
		t.Fatal("save changed running process")
	}
	if _, err = s.Save(initial.Version, map[string]*string{}); !errors.Is(err, ErrConflict) {
		t.Fatal("stale write accepted", err)
	}
	kept, err := s.Save(saved.Version, map[string]*string{"FRONTEND_ORIGIN": nil})
	if err != nil {
		t.Fatal(err)
	}
	if f := findField(t, kept, "FRONTEND_ORIGIN"); f.Source != "environment" || f.Value != "https://environment.example" || f.Pending {
		t.Fatal("restore did not use original environment", f)
	}
	disk, _, err := read(s.path)
	if err != nil || disk["DATABASE_URL"] != "postgres://synthetic:password@localhost/db" {
		t.Fatal("omitted credential lost", err)
	}
	cleared, err := s.Save(kept.Version, map[string]*string{"DATABASE_URL": pointer("")})
	if err != nil || findField(t, cleared, "DATABASE_URL").Configured {
		t.Fatal("explicit clear failed", err)
	}
}

func TestRejectsProtectedUnknownAndMalformedConfig(t *testing.T) {
	s := configStore(t)
	initial, _ := s.Report()
	for _, key := range []string{"STUDIO_CONFIG_FILE", "STUDIO_KEK_BASE64", "STUDIO_KEK_FILE", "MODEL_CONFIG_KEK_BASE64", "MODEL_CONFIG_KEK_FILE", "STORAGE_BACKEND", "DIGITAL_HUMAN_PHOTO_COMMAND", "UNKNOWN"} {
		if _, err := s.Save(initial.Version, map[string]*string{key: pointer("x")}); !errors.Is(err, ErrInput) {
			t.Fatal("protected or legacy key accepted", key, err)
		}
	}
	for key, value := range map[string]string{
		"FRONTEND_ORIGIN":            "bad\nvalue",
		"AUTH_COOKIE_SECURE":         "yes",
		"BLOB_S3_USE_PATH_STYLE":     "1",
		"PG_MAX_CONNS":               "0",
		"WORKER_CONCURRENCY":         "99",
		"AUTH_ALLOWED_EMAIL_DOMAINS": "bad domain.com",
		"AUTH_TRUSTED_PROXY_CIDRS":   "not-a-cidr",
	} {
		if _, err := s.Save(initial.Version, map[string]*string{key: pointer(value)}); !errors.Is(err, ErrInput) {
			t.Fatal("bad value accepted", key, err)
		}
	}
	writePrivateTestFile(t, s.path, []byte(`{"STUDIO_KEK_BASE64":"elsewhere"}`))
	if _, err := s.Report(); !errors.Is(err, ErrInput) {
		t.Fatal("malformed config not rejected", err)
	}
}

func TestStartupLoadAndRemovingOverride(t *testing.T) {
	old := beforeLoad
	t.Cleanup(func() { beforeLoad = old })
	t.Setenv("FRONTEND_ORIGIN", "https://environment.example")
	s := configStore(t)
	initial, _ := s.Report()
	if _, err := s.Save(initial.Version, map[string]*string{"FRONTEND_ORIGIN": pointer("https://file.example")}); err != nil {
		t.Fatal(err)
	}
	if err := Load(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("FRONTEND_ORIGIN") != "https://file.example" {
		t.Fatal("startup did not apply file")
	}
	restarted, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	active, _ := restarted.Report()
	if active.RestartRequired {
		t.Fatal("restart still pending after load")
	}
	removed, err := restarted.Save(active.Version, map[string]*string{"FRONTEND_ORIGIN": nil})
	if err != nil {
		t.Fatal(err)
	}
	f := findField(t, removed, "FRONTEND_ORIGIN")
	if f.Value != "https://environment.example" || !f.Pending || !removed.RestartRequired {
		t.Fatal("removing override lost environment baseline", f)
	}
}

func TestV2ConfigFieldsAndSecrets(t *testing.T) {
	t.Setenv("BLOB_S3_ENDPOINT", "https://synthetic:private@minio.local/path?token=private")
	s := configStore(t)
	r, err := s.Report()
	if err != nil {
		t.Fatal(err)
	}
	f := findField(t, r, "BLOB_S3_ENDPOINT")
	if !f.Secret || f.Value != "" {
		t.Fatal("embedded URL credentials leaked")
	}
	if !findField(t, r, "STUDIO_KEK_BASE64").Secret || !findField(t, r, "STUDIO_KEK_BASE64").ReadOnly {
		t.Fatal("STUDIO_KEK_BASE64 must be secret and read-only")
	}
	saved, err := s.Save(r.Version, map[string]*string{
		"AUTH_ALLOWED_EMAIL_DOMAINS": pointer("corp.example.com, studio.example.org"),
		"PG_MAX_CONNS":               pointer("32"),
		"WORKER_CONCURRENCY":         pointer("4"),
		"BLOB_S3_USE_PATH_STYLE":     pointer("true"),
		"AUTH_TRUSTED_PROXY_CIDRS":   pointer("10.0.0.0/8,127.0.0.1/32"),
	})
	if err != nil {
		t.Fatal("valid v2 fields rejected:", err)
	}
	if findField(t, saved, "PG_MAX_CONNS").Value != "32" || findField(t, saved, "BLOB_S3_USE_PATH_STYLE").Value != "true" {
		t.Fatal("saved v2 values mismatch")
	}
}

func TestS3RegionOptionalForSilo(t *testing.T) {
	t.Setenv("BLOB_S3_REGION", "us-east-1")
	s := configStore(t)
	r, err := s.Report()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.Save(r.Version, map[string]*string{
		"BLOB_S3_ENDPOINT":       pointer("https://silo.example.internal"),
		"BLOB_S3_BUCKET":         pointer("studio-media"),
		"BLOB_S3_REGION":         pointer(""),
		"BLOB_S3_USE_PATH_STYLE": pointer("true"),
	})
	if err != nil {
		t.Fatalf("expected empty BLOB_S3_REGION for Silo/MinIO to save cleanly, got %v", err)
	}
	regionField := findField(t, saved, "BLOB_S3_REGION")
	if regionField.Value != "" || regionField.Source != "file" {
		t.Fatalf("expected BLOB_S3_REGION overridden to empty string, got %+v", regionField)
	}
}
