package envelope

import (
	"encoding/json"
	"strings"
	"sync"
)

// JSONCipher adapts KEK->DEK envelope encryption to plain JSON strings matching RotatePhase2KEK.
type JSONCipher struct {
	mu      sync.RWMutex
	keyID   string
	kek     []byte
	keyring Keyring
}

// NewJSONCipher builds a JSONCipher for active keyID and 32-byte kek.
func NewJSONCipher(keyID string, kek []byte) (*JSONCipher, error) {
	if strings.TrimSpace(keyID) == "" {
		return nil, ErrInvalidKeyID
	}
	if len(kek) != KeySize {
		return nil, ErrInvalidKey
	}
	cp := make([]byte, KeySize)
	copy(cp, kek)
	return &JSONCipher{
		keyID:   strings.TrimSpace(keyID),
		kek:     cp,
		keyring: Keyring{strings.TrimSpace(keyID): cp},
	}, nil
}

// Encrypt seals plaintext under a fresh DEK wrapped with the active KEK and encodes Envelope as JSON.
func (c *JSONCipher) Encrypt(aad, plaintext string) (string, error) {
	if c == nil {
		return "", ErrInvalidKey
	}
	c.mu.RLock()
	keyID := c.keyID
	kek := c.kek
	c.mu.RUnlock()

	env, err := Encrypt(kek, keyID, []byte(plaintext), []byte(aad))
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return "", &EnvelopeError{Reason: "marshal envelope", Err: err}
	}
	return string(raw), nil
}

// Decrypt unmarshals JSON Envelope, unwraps DEK from keyring, and decrypts plaintext.
func (c *JSONCipher) Decrypt(aad, encoded string) (string, error) {
	if c == nil {
		return "", ErrInvalidKey
	}
	var env Envelope
	if err := json.Unmarshal([]byte(encoded), &env); err != nil {
		return "", ErrInvalidEnvelope
	}
	c.mu.RLock()
	kr := c.keyring
	c.mu.RUnlock()

	pt, err := Decrypt(kr, &env, []byte(aad))
	if err != nil {
		return "", err
	}
	defer clear(pt)
	return string(pt), nil
}
