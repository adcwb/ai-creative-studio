package douyincli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildTestArchive(t *testing.T, isZip bool, binName string) []byte {
	t.Helper()
	var buf bytes.Buffer
	if isZip {
		zw := zip.NewWriter(&buf)
		w1, _ := zw.Create(binName)
		_, _ = w1.Write([]byte("fake-douyin-binary"))
		w2, _ := zw.Create("skills/douyin-open-cli/SKILL.md")
		_, _ = w2.Write([]byte("---\nname: douyin-open-cli\n---\n"))
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	binBytes := []byte("fake-douyin-binary")
	_ = tw.WriteHeader(&tar.Header{Name: binName, Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(binBytes))})
	_, _ = tw.Write(binBytes)
	skillBytes := []byte("---\nname: douyin-open-cli\n---\n")
	_ = tw.WriteHeader(&tar.Header{Name: "skills/douyin-open-cli/SKILL.md", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(skillBytes))})
	_, _ = tw.Write(skillBytes)
	_ = tw.Close()
	_ = gw.Close()
	return buf.Bytes()
}

func TestInstallerVerifiesSHA256AndExtractsBinaryAndSkill(t *testing.T) {
	ver := "1.0.12"
	archiveName, isZip, err := platformArchiveName(ver)
	if err != nil {
		t.Fatal(err)
	}
	binName := binaryFileName()
	archiveBytes := buildTestArchive(t, isZip, binName)
	sum := sha256.Sum256(archiveBytes)
	manifest := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), archiveName)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/version":
			_, _ = fmt.Fprintf(w, `{"data":{"latest_version":%q}}`, ver)
		case "/cdn/SHA256SUMS-" + ver:
			_, _ = w.Write([]byte(manifest))
		case "/cdn/" + archiveName:
			_, _ = w.Write(archiveBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	inst := NewInstallerWithEndpoints(dataDir, srv.URL+"/version", srv.URL+"/cdn", srv.Client())
	gotVer, binPath, skillPath, err := inst.InstallOrUpdate(context.Background())
	if err != nil {
		t.Fatalf("InstallOrUpdate failed: %v", err)
	}
	if gotVer != ver {
		t.Fatalf("expected version %q, got %q", ver, gotVer)
	}
	if _, err := os.Stat(binPath); err != nil {
		t.Fatalf("expected extracted binary at %s: %v", binPath, err)
	}
	if _, err := os.Stat(skillPath); err != nil {
		t.Fatalf("expected extracted SKILL.md at %s: %v", skillPath, err)
	}
}

func TestInstallerRejectsChecksumMismatch(t *testing.T) {
	ver := "1.0.12"
	archiveName, isZip, err := platformArchiveName(ver)
	if err != nil {
		t.Fatal(err)
	}
	archiveBytes := buildTestArchive(t, isZip, binaryFileName())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/version":
			_, _ = fmt.Fprintf(w, `{"data":{"latest_version":%q}}`, ver)
		case "/cdn/SHA256SUMS-" + ver:
			_, _ = fmt.Fprintf(w, "%s  %s\n", strings.Repeat("0", 64), archiveName)
		case "/cdn/" + archiveName:
			_, _ = w.Write(archiveBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	inst := NewInstallerWithEndpoints(t.TempDir(), srv.URL+"/version", srv.URL+"/cdn", srv.Client())
	if _, _, _, err := inst.InstallOrUpdate(context.Background()); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected SHA-256 mismatch error, got %v", err)
	}
}

func TestRunnerPerUserAuthDirAndQRDataURI(t *testing.T) {
	dataDir := t.TempDir()
	qrPath := filepath.Join(dataDir, "qr.png")
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53, 0xDE,
	}
	if err := os.WriteFile(qrPath, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	helperSrcDir := t.TempDir()
	helperMain := fmt.Sprintf(`package main

import (
	"fmt"
	"os"
)

func main() {
	args := os.Args[1:]
	if len(args) >= 1 && args[0] == "--version" {
		fmt.Println("douyin-open-cli 1.0.12")
		return
	}
	if len(args) >= 2 && args[0] == "video" && args[1] == "--help" {
		fmt.Println("Available Commands:\n  list     List published videos\n  text     Extract text\n  parse    Parse video metadata")
		return
	}
	if len(args) >= 2 && args[0] == "auth" && args[1] == "login" {
		fmt.Printf("{\"ok\":true,\"data\":{\"status\":\"pending\",\"qr_image_path\":%%q,\"expires_at\":\"2026-12-08T00:00:00Z\"}}\n", %q)
		return
	}
	if len(args) >= 2 && args[0] == "video" && args[1] == "text" {
		fmt.Println("{\"ok\":true,\"data\":{\"item_id\":\"123\",\"high_quality_text\":\"测试提取文案\"}}")
		return
	}
	if len(args) >= 2 && args[0] == "auth" && args[1] == "status" {
		fmt.Printf("{\"ok\":true,\"data\":{\"logged_in\":true,\"open_id\":%%q}}\n", os.Getenv("DOUYIN_OPEN_CLI_AUTH_DIR"))
		return
	}
	fmt.Println("{\"ok\":true,\"data\":{}}")
}
`, qrPath)
	mainPath := filepath.Join(helperSrcDir, "main.go")
	if err := os.WriteFile(mainPath, []byte(helperMain), 0o600); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(dataDir, binaryFileName())
	buildCmd := exec.Command("go", "build", "-o", binPath, mainPath)
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake cli failed: %v\n%s", err, string(out))
	}

	t.Setenv("DOUYIN_CLI_BIN", binPath)
	runner := NewRunner(dataDir)

	installed, _, ver, _, _, writeReady := runner.BinaryStatus(context.Background())
	if !installed || ver != "1.0.12" || writeReady {
		t.Fatalf("unexpected BinaryStatus: installed=%v ver=%q writeReady=%v", installed, ver, writeReady)
	}

	st, err := runner.AuthStatus(context.Background(), "usr_alice")
	if err != nil || !st.LoggedIn || !strings.Contains(st.OpenID, "usr_alice") {
		t.Fatalf("expected per-user isolated auth dir, got %+v err=%v", st, err)
	}

	begin, err := runner.BeginAuth(context.Background(), "usr_1", false)
	if err != nil {
		t.Fatalf("BeginAuth failed: %v", err)
	}
	if begin.Status != "pending" || !strings.HasPrefix(begin.QRDataURI, "data:image/png;base64,") {
		t.Fatalf("unexpected QR begin result: %+v", begin)
	}

	txt, err := runner.ExtractVideoText(context.Background(), "usr_1", "123")
	if err != nil || txt.HighQualityText != "测试提取文案" {
		t.Fatalf("ExtractVideoText failed: %+v err=%v", txt, err)
	}
}

func TestExtractFromTarGzAndZip(t *testing.T) {
	tarRaw := buildTestArchive(t, false, "douyin-open-cli")
	tarBin, tarSkill, err := extractFromTarGz(tarRaw, "douyin-open-cli")
	if err != nil || string(tarBin) != "fake-douyin-binary" || !strings.Contains(string(tarSkill), "douyin-open-cli") {
		t.Fatalf("extractFromTarGz failed: bin=%q skill=%q err=%v", string(tarBin), string(tarSkill), err)
	}

	zipRaw := buildTestArchive(t, true, "douyin-open-cli.exe")
	zipBin, zipSkill, err := extractFromZip(zipRaw, "douyin-open-cli.exe")
	if err != nil || string(zipBin) != "fake-douyin-binary" || !strings.Contains(string(zipSkill), "douyin-open-cli") {
		t.Fatalf("extractFromZip failed: bin=%q skill=%q err=%v", string(zipBin), string(zipSkill), err)
	}
}

func TestHasWriteVideoSubcommand(t *testing.T) {
	readOnlyHelp := []byte("Available Commands:\n  list     List published videos\n  text     Extract high quality text\n")
	if hasWriteVideoSubcommand(readOnlyHelp) {
		t.Fatalf("expected false for read-only 'list  List published videos' help text")
	}
	writeHelp := []byte("Available Commands:\n  list     List published videos\n  publish  Publish a video to Douyin\n")
	if !hasWriteVideoSubcommand(writeHelp) {
		t.Fatalf("expected true when publish subcommand is listed")
	}
}

func TestWithEnvAndEnvelopeErrMessage(t *testing.T) {
	merged := withEnv([]string{"HOME=/old", "PATH=/bin", "HOME=/dup"}, map[string]string{
		"HOME":           "/app/data/douyin-home",
		"XDG_CACHE_HOME": "/app/data/douyin-cache",
	})
	homeCount := 0
	for _, entry := range merged {
		if strings.HasPrefix(entry, "HOME=") {
			homeCount++
			if entry != "HOME=/app/data/douyin-home" {
				t.Fatalf("unexpected HOME value: %q", entry)
			}
		}
	}
	if homeCount != 1 {
		t.Fatalf("expected deduplicated HOME count 1, got %d (%v)", homeCount, merged)
	}

	env := cliEnvelope{Error: &struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		LogID   string `json:"log_id"`
	}{Code: "AUTH_DEVICE_UNAVAILABLE", Message: "PC device identity unavailable", LogID: "log_123"}}
	msg := envelopeErrMessage(env, "发起抖音扫码登录失败")
	if !strings.Contains(msg, "发起抖音扫码登录失败:") || !strings.Contains(msg, "PC device identity unavailable") || !strings.Contains(msg, "log_123") {
		t.Fatalf("unexpected envelopeErrMessage: %q", msg)
	}
}
