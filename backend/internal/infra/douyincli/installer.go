package douyincli

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/douyin"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/nativefs"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

const (
	defaultVersionURL = "https://open.douyin.com/api/douyin/v1/cli/version/"
	defaultCDNBase    = "https://lf-aihub.douyinpic.com/obj/developer/douyin-open-cli"
	maxArchiveBytes   = 128 << 20
	maxManifestBytes  = 1 << 20
	maxBinaryBytes    = 96 << 20
	maxSkillBytes     = 2 << 20
)

var semverPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

type Installer struct {
	dataDir    string
	versionURL string
	cdnBaseURL string
	httpClient *http.Client
}

func NewInstaller(dataDir string) *Installer {
	abs, err := filepath.Abs(strings.TrimSpace(dataDir))
	if err != nil || abs == "" {
		abs = filepath.Join(".", "data")
	}
	return &Installer{
		dataDir:    abs,
		versionURL: defaultVersionURL,
		cdnBaseURL: defaultCDNBase,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
}

func NewInstallerWithEndpoints(dataDir, versionURL, cdnBaseURL string, client *http.Client) *Installer {
	inst := NewInstaller(dataDir)
	if strings.TrimSpace(versionURL) != "" {
		inst.versionURL = strings.TrimSpace(versionURL)
	}
	if strings.TrimSpace(cdnBaseURL) != "" {
		inst.cdnBaseURL = strings.TrimRight(strings.TrimSpace(cdnBaseURL), "/")
	}
	if client != nil {
		inst.httpClient = client
	}
	return inst
}

func (i *Installer) CheckLatestVersion(ctx context.Context) (string, error) {
	if i.versionURL == defaultVersionURL {
		if err := netguard.ValidateOutboundEndpoint(i.versionURL); err != nil {
			return "", err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, i.versionURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := i.httpClient.Do(req)
	if err != nil {
		return "", douyin.NewError(502, "douyin_version_check_failed", fmt.Sprintf("查询官方版本接口失败: %v", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", douyin.NewError(502, "douyin_version_check_failed", fmt.Sprintf("查询官方版本接口返回 HTTP %d", resp.StatusCode))
	}
	var payload struct {
		Data struct {
			LatestVersion string `json:"latest_version"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return "", douyin.NewError(502, "douyin_version_check_failed", "解析版本接口 JSON 失败")
	}
	ver := strings.TrimSpace(payload.Data.LatestVersion)
	if !semverPattern.MatchString(ver) {
		return "", douyin.NewError(502, "douyin_version_check_failed", "官方版本格式非法")
	}
	return ver, nil
}

func platformArchiveName(version string) (archiveName string, isZip bool, err error) {
	goos := runtime.GOOS
	arch := runtime.GOARCH
	switch goos {
	case "windows", "linux", "darwin":
	default:
		return "", false, fmt.Errorf("不支持的操作系统: %s", goos)
	}
	switch arch {
	case "amd64", "arm64":
	default:
		return "", false, fmt.Errorf("不支持的 CPU 架构: %s", arch)
	}
	if goos == "windows" {
		return fmt.Sprintf("douyin-open-cli-%s-%s-%s.zip", version, goos, arch), true, nil
	}
	return fmt.Sprintf("douyin-open-cli-%s-%s-%s.tar.gz", version, goos, arch), false, nil
}

func (i *Installer) fetchBytes(ctx context.Context, targetURL string, limit int64) ([]byte, error) {
	if i.cdnBaseURL == defaultCDNBase {
		if err := netguard.ValidateOutboundEndpoint(targetURL); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := i.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, targetURL)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("下载内容超过限制 (%d bytes)", limit)
	}
	return data, nil
}

func parseChecksumForFile(manifest []byte, filename string) (string, error) {
	var matched string
	count := 0
	scanner := bufio.NewScanner(bytes.NewReader(manifest))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.TrimPrefix(fields[len(fields)-1], "*") == filename {
			matched = strings.ToLower(fields[0])
			count++
		}
	}
	if count != 1 || len(matched) != 64 {
		return "", fmt.Errorf("SHA256SUMS 校验清单缺少或存在重复项: %s", filename)
	}
	return matched, nil
}

func (i *Installer) InstallOrUpdate(ctx context.Context) (string, string, string, error) {
	ver, err := i.CheckLatestVersion(ctx)
	if err != nil {
		return "", "", "", err
	}
	archiveName, isZip, err := platformArchiveName(ver)
	if err != nil {
		return "", "", "", douyin.NewError(400, "unsupported_platform", err.Error())
	}

	manifestBytes, err := i.fetchBytes(ctx, fmt.Sprintf("%s/SHA256SUMS-%s", i.cdnBaseURL, ver), maxManifestBytes)
	if err != nil {
		return "", "", "", douyin.NewError(502, "douyin_install_failed", fmt.Sprintf("下载校验清单失败: %v", err))
	}
	expectedHash, err := parseChecksumForFile(manifestBytes, archiveName)
	if err != nil {
		return "", "", "", douyin.NewError(502, "douyin_checksum_error", err.Error())
	}

	archiveBytes, err := i.fetchBytes(ctx, fmt.Sprintf("%s/%s", i.cdnBaseURL, archiveName), maxArchiveBytes)
	if err != nil {
		return "", "", "", douyin.NewError(502, "douyin_install_failed", fmt.Sprintf("下载官方 CLI 压缩包失败: %v", err))
	}
	actualSum := sha256.Sum256(archiveBytes)
	if hex.EncodeToString(actualSum[:]) != expectedHash {
		return "", "", "", douyin.NewError(502, "douyin_checksum_mismatch", "官方发行包 SHA-256 校验失败，已中止安装")
	}

	binName := binaryFileName()
	var binData, skillData []byte
	if isZip {
		binData, skillData, err = extractFromZip(archiveBytes, binName)
	} else {
		binData, skillData, err = extractFromTarGz(archiveBytes, binName)
	}
	if err != nil {
		return "", "", "", douyin.NewError(502, "douyin_extract_failed", err.Error())
	}
	if len(binData) == 0 {
		return "", "", "", douyin.NewError(502, "douyin_extract_failed", "发行包中未包含可执行文件 "+binName)
	}

	binDir := filepath.Join(i.dataDir, "bin")
	if err := nativefs.EnsurePrivateDirectory(binDir); err != nil {
		return "", "", "", douyin.NewError(500, "storage_error", fmt.Sprintf("创建二进制目录失败: %v", err))
	}
	targetBin := filepath.Join(binDir, binName)
	tmpBin := targetBin + ".tmp"
	if err := os.WriteFile(tmpBin, binData, 0o755); err != nil {
		return "", "", "", douyin.NewError(500, "storage_error", fmt.Sprintf("写入二进制文件失败: %v", err))
	}
	if err := os.Rename(tmpBin, targetBin); err != nil {
		_ = os.Remove(tmpBin)
		return "", "", "", douyin.NewError(500, "storage_error", fmt.Sprintf("替换二进制文件失败: %v", err))
	}

	skillPath := ""
	if len(skillData) > 0 {
		cfgDir := filepath.Join(i.dataDir, "douyin-config")
		if err := nativefs.EnsurePrivateDirectory(cfgDir); err == nil {
			targetSkill := filepath.Join(cfgDir, "SKILL.md")
			if os.WriteFile(targetSkill, skillData, 0o600) == nil {
				skillPath = targetSkill
			}
		}
	}
	return ver, targetBin, skillPath, nil
}

func extractFromZip(raw []byte, binName string) (binData []byte, skillData []byte, err error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, nil, err
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := filepath.Base(f.Name)
		cleanSlash := filepath.ToSlash(f.Name)
		switch {
		case base == binName:
			binData, err = readLimitedZipFile(f, maxBinaryBytes)
			if err != nil {
				return nil, nil, err
			}
		case strings.HasSuffix(cleanSlash, "skills/douyin-open-cli/SKILL.md"):
			skillData, err = readLimitedZipFile(f, maxSkillBytes)
			if err != nil {
				return nil, nil, err
			}
		}
	}
	return binData, skillData, nil
}

func readLimitedZipFile(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("压缩包条目体积超出限制")
	}
	return data, nil
}

func extractFromTarGz(raw []byte, binName string) (binData []byte, skillData []byte, err error) {
	gzr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, err
	}
	defer gzr.Close()
	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if !hdr.FileInfo().Mode().IsRegular() {
			continue
		}
		base := filepath.Base(hdr.Name)
		cleanSlash := filepath.ToSlash(hdr.Name)
		switch {
		case base == binName:
			binData, err = io.ReadAll(io.LimitReader(tr, maxBinaryBytes+1))
			if err != nil {
				return nil, nil, err
			}
			if int64(len(binData)) > maxBinaryBytes {
				return nil, nil, errors.New("二进制文件体积超出限制")
			}
		case strings.HasSuffix(cleanSlash, "skills/douyin-open-cli/SKILL.md"):
			skillData, err = io.ReadAll(io.LimitReader(tr, maxSkillBytes+1))
			if err != nil {
				return nil, nil, err
			}
			if int64(len(skillData)) > maxSkillBytes {
				return nil, nil, errors.New("SKILL.md 体积超出限制")
			}
		}
	}
	return binData, skillData, nil
}
