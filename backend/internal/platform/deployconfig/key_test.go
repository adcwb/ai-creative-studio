package deployconfig

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/platform/nativefs"
)

func writePrivateTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := nativefs.EnsurePrivateDirectory(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	f, err := nativefs.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|nativefs.NoFollow, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadKEKFromEnvAndFallback(t *testing.T) {
	t.Setenv("STUDIO_KEK_BASE64", "")
	t.Setenv("STUDIO_KEK_FILE", "")
	t.Setenv("MODEL_CONFIG_KEK_BASE64", "")
	t.Setenv("MODEL_CONFIG_KEK_FILE", "")

	if _, err := LoadKEK(); !errors.Is(err, ErrKey) {
		t.Fatalf("expected ErrKey when unconfigured, got %v", err)
	}

	studioKey := bytes.Repeat([]byte{0x11}, 32)
	modelKey := bytes.Repeat([]byte{0x22}, 32)
	t.Setenv("MODEL_CONFIG_KEK_BASE64", base64.StdEncoding.EncodeToString(modelKey))
	got, err := ModelKey()
	if err != nil || !bytes.Equal(got, modelKey) {
		t.Fatalf("fallback MODEL_CONFIG_KEK_BASE64 failed: %v", err)
	}

	t.Setenv("STUDIO_KEK_BASE64", base64.StdEncoding.EncodeToString(studioKey))
	got, err = LoadKEK()
	if err != nil || !bytes.Equal(got, studioKey) {
		t.Fatalf("STUDIO_KEK_BASE64 did not take priority: %v", err)
	}

	t.Setenv("STUDIO_KEK_BASE64", "not-valid-base64")
	if _, err := LoadKEK(); !errors.Is(err, ErrKey) {
		t.Fatalf("invalid base64 accepted: %v", err)
	}

	t.Setenv("STUDIO_KEK_BASE64", base64.StdEncoding.EncodeToString([]byte("too-short")))
	if _, err := LoadKEK(); !errors.Is(err, ErrKey) {
		t.Fatalf("short key accepted: %v", err)
	}
}

func TestLoadKEKFromPrivateFile(t *testing.T) {
	t.Setenv("STUDIO_KEK_BASE64", "")
	t.Setenv("MODEL_CONFIG_KEK_BASE64", "")
	t.Setenv("STUDIO_KEK_FILE", "")
	t.Setenv("MODEL_CONFIG_KEK_FILE", "")

	privDir := filepath.Join(t.TempDir(), "private")
	missingPath := filepath.Join(privDir, "missing.key")
	t.Setenv("STUDIO_KEK_FILE", missingPath)
	if _, err := LoadKEK(); !errors.Is(err, ErrKey) {
		t.Fatalf("missing key file should return ErrKey, got %v", err)
	}

	keyPath := filepath.Join(privDir, "studio.key")
	want := bytes.Repeat([]byte{0x33}, 32)
	writePrivateTestFile(t, keyPath, []byte(base64.StdEncoding.EncodeToString(want)+"\n"))
	t.Setenv("STUDIO_KEK_FILE", keyPath)
	got, err := LoadKEK()
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("LoadKEK from private file failed: %v", err)
	}

	corruptPath := filepath.Join(privDir, "corrupt.key")
	writePrivateTestFile(t, corruptPath, []byte("corrupt"))
	t.Setenv("STUDIO_KEK_FILE", corruptPath)
	if _, err := LoadKEK(); !errors.Is(err, ErrKey) {
		t.Fatalf("corrupt key file accepted: %v", err)
	}

	fallbackPath := filepath.Join(privDir, "fallback.key")
	writePrivateTestFile(t, fallbackPath, []byte(base64.StdEncoding.EncodeToString(want)))
	t.Setenv("STUDIO_KEK_FILE", "")
	t.Setenv("MODEL_CONFIG_KEK_FILE", fallbackPath)
	got, err = LoadKEK()
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("LoadKEK from MODEL_CONFIG_KEK_FILE failed: %v", err)
	}
}
