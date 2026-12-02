package asset

import (
	"path/filepath"
	"strings"
)

const (
	DefaultUploadChunkSize = 5 * 1024 * 1024
	MaxUploadChunkSize     = 32 * 1024 * 1024
	MaxUploadTotalSize     = 1024 * 1024 * 1024
)

func IsValidKind(kind AssetKind) bool {
	switch kind {
	case KindCharacter, KindScene, KindProp, KindBrand, KindAudio, KindImage, KindVideo:
		return true
	default:
		return false
	}
}

func NormalizeSHA256(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return "", nil
	}
	if len(v) != 64 {
		return "", ErrValidation("sha256", "SHA-256 必须为 64 位十六进制摘要")
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return "", ErrValidation("sha256", "SHA-256 包含非法十六进制字符")
		}
	}
	return v, nil
}

func ExtensionForMedia(filename, contentType string) string {
	ext := strings.ToLower(strings.TrimSpace(filepath.Ext(filename)))
	if ext != "" && len(ext) <= 10 && !strings.ContainsAny(ext, `/\ `) {
		return ext
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch ct {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "audio/mpeg", "audio/mp3":
		return ".mp3"
	case "audio/wav", "audio/x-wav":
		return ".wav"
	case "audio/ogg":
		return ".ogg"
	case "audio/mp4", "audio/aac":
		return ".m4a"
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "video/quicktime":
		return ".mov"
	default:
		return ".bin"
	}
}

func ScopeCodeFromLevel(level int) string {
	switch level {
	case 1:
		return "self"
	case 2:
		return "group"
	case 3, 4:
		return "dept"
	case 5:
		return "company"
	default:
		return "self"
	}
}

func ScopeLevelFromCode(code string, fallbackLevel int) int {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "self":
		return 1
	case "group":
		return 2
	case "dept":
		if fallbackLevel == 4 {
			return 4
		}
		return 3
	case "company":
		return 5
	default:
		if fallbackLevel >= 1 && fallbackLevel <= 5 {
			return fallbackLevel
		}
		return 1
	}
}

func ValidateAsset(a *Asset) error {
	if a == nil {
		return ErrValidation("asset", "资产不能为空")
	}
	a.Name = strings.TrimSpace(a.Name)
	if a.Name == "" {
		return ErrValidation("name", "资产名称不能为空")
	}
	switch a.Kind {
	case KindCharacter, KindScene, KindProp, KindBrand, KindAudio, KindImage, KindVideo:
	default:
		return ErrValidation("kind", "资产类型必须为 character、scene、prop、brand、audio、image 或 video")
	}
	a.ScopeLevel = ScopeLevelFromCode(a.ScopeCode, a.ScopeLevel)
	if a.ScopeLevel < 1 || a.ScopeLevel > 5 {
		return ErrValidation("scope_level", "数据可见范围必须在 1 到 5 之间")
	}
	a.ScopeCode = ScopeCodeFromLevel(a.ScopeLevel)
	if a.LockedVersion <= 0 {
		a.LockedVersion = 1
	}
	return nil
}
