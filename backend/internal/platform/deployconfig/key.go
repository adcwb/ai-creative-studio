package deployconfig

import (
	"encoding/base64"
	"errors"
	"os"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/platform/nativefs"
)

// ErrKey indicates that no valid 32-byte deployment KEK was explicitly configured.
var ErrKey = errors.New("credential encryption key unavailable")

// LoadKEK explicitly loads a 32-byte key encryption key from environment or a
// private key file (STUDIO_KEK_BASE64/STUDIO_KEK_FILE, falling back to
// MODEL_CONFIG_KEK_BASE64/MODEL_CONFIG_KEK_FILE). It never auto-creates keys.
func LoadKEK() ([]byte, error) {
	for _, envKey := range []string{"STUDIO_KEK_BASE64", "MODEL_CONFIG_KEK_BASE64"} {
		if raw := strings.TrimSpace(os.Getenv(envKey)); raw != "" {
			key, err := base64.StdEncoding.DecodeString(raw)
			if err != nil || len(key) != 32 {
				return nil, ErrKey
			}
			return key, nil
		}
	}
	var path string
	for _, envKey := range []string{"STUDIO_KEK_FILE", "MODEL_CONFIG_KEK_FILE"} {
		if p := strings.TrimSpace(os.Getenv(envKey)); p != "" {
			path = p
			break
		}
	}
	if path == "" {
		return nil, ErrKey
	}
	if err := nativefs.CheckPrivateFile(path); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, ErrKey
	}
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	clear(raw)
	if err != nil || len(key) != 32 {
		return nil, ErrKey
	}
	return key, nil
}

// ModelKey is an alias for LoadKEK.
func ModelKey() ([]byte, error) {
	return LoadKEK()
}
