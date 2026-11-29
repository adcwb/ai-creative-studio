// Package envelope implements KEK->DEK AES-256-GCM envelope encryption and key rotation.
package envelope

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/adcwb/ai-creative-studio/backend/internal/platform/deployconfig"
)

const (
	// KeySize is the required AES-256 key length in bytes.
	KeySize = 32
	// CurrentVersion is the active envelope format version.
	CurrentVersion = 1
	gcmNonceSize   = 12
)

// EnvelopeError identifies envelope encryption, decryption, or rotation failures.
type EnvelopeError struct {
	Reason string
	Err    error
}

func (e *EnvelopeError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("envelope: %s: %v", e.Reason, e.Err)
	}
	return fmt.Sprintf("envelope: %s", e.Reason)
}

func (e *EnvelopeError) Unwrap() error { return e.Err }

func (e *EnvelopeError) DiagnosticCode() string { return "envelope_error" }

var (
	ErrInvalidKey       = &EnvelopeError{Reason: "32-byte key required"}
	ErrInvalidKeyID     = &EnvelopeError{Reason: "key_id required"}
	ErrUnknownKeyID     = &EnvelopeError{Reason: "unknown key_id"}
	ErrInvalidEnvelope  = &EnvelopeError{Reason: "invalid envelope"}
	ErrDecryptFailed    = &EnvelopeError{Reason: "decryption failed"}
	ErrRotationRejected = &EnvelopeError{Reason: "rotation requires a distinct key"}
)

// Envelope stores a KEK-wrapped DEK alongside the DEK-encrypted ciphertext.
type Envelope struct {
	Version    int    `json:"version"`
	KeyID      string `json:"key_id"`
	WrappedDEK []byte `json:"wrapped_dek"`
	Ciphertext []byte `json:"ciphertext"`
}

// Keyring maps key identifiers to 32-byte AES-256 KEKs.
type Keyring map[string][]byte

// LoadKEK loads the active 32-byte KEK from deployment environment/file settings.
func LoadKEK() ([]byte, error) {
	key, err := deployconfig.LoadKEK()
	if err != nil {
		return nil, &EnvelopeError{Reason: "load kek", Err: err}
	}
	return key, nil
}

// Encrypt generates a fresh 32-byte DEK, encrypts plaintext with the DEK using
// AES-256-GCM and aad, and wraps the DEK with kek bound to keyID and aad.
func Encrypt(kek []byte, keyID string, plaintext, aad []byte) (*Envelope, error) {
	if len(kek) != KeySize {
		return nil, ErrInvalidKey
	}
	if keyID == "" {
		return nil, ErrInvalidKeyID
	}

	dek := make([]byte, KeySize)
	defer clear(dek)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, &EnvelopeError{Reason: "generate dek", Err: err}
	}

	wrapAAD := buildWrapAAD(keyID, aad)
	defer clear(wrapAAD)

	wrappedDEK, err := sealGCM(kek, dek, wrapAAD)
	if err != nil {
		return nil, err
	}

	ciphertext, err := sealGCM(dek, plaintext, aad)
	if err != nil {
		clear(wrappedDEK)
		return nil, err
	}

	return &Envelope{
		Version:    CurrentVersion,
		KeyID:      keyID,
		WrappedDEK: wrappedDEK,
		Ciphertext: ciphertext,
	}, nil
}

// Decrypt unwraps the DEK using the matching KEK from keyring and decrypts ciphertext.
func Decrypt(keyring Keyring, env *Envelope, aad []byte) ([]byte, error) {
	if env == nil || env.Version != CurrentVersion || env.KeyID == "" || len(env.WrappedDEK) == 0 || len(env.Ciphertext) == 0 {
		return nil, ErrInvalidEnvelope
	}
	kek, ok := keyring[env.KeyID]
	if !ok {
		return nil, ErrUnknownKeyID
	}
	if len(kek) != KeySize {
		return nil, ErrInvalidKey
	}

	wrapAAD := buildWrapAAD(env.KeyID, aad)
	defer clear(wrapAAD)

	dek, err := openGCM(kek, env.WrappedDEK, wrapAAD)
	if err != nil {
		return nil, err
	}
	defer clear(dek)
	if len(dek) != KeySize {
		return nil, ErrInvalidEnvelope
	}

	plaintext, err := openGCM(dek, env.Ciphertext, aad)
	if err != nil {
		return nil, err
	}
	return plaintext, nil
}

// Rotate re-wraps the DEK under newKEK/newKeyID without exposing or re-encrypting plaintext.
func Rotate(keyring Keyring, newKEK []byte, newKeyID string, env *Envelope, aad []byte) (*Envelope, error) {
	if len(newKEK) != KeySize {
		return nil, ErrInvalidKey
	}
	if newKeyID == "" {
		return nil, ErrInvalidKeyID
	}
	if env == nil || env.Version != CurrentVersion || env.KeyID == "" || len(env.WrappedDEK) == 0 || len(env.Ciphertext) == 0 {
		return nil, ErrInvalidEnvelope
	}
	oldKEK, ok := keyring[env.KeyID]
	if !ok {
		return nil, ErrUnknownKeyID
	}
	if len(oldKEK) != KeySize {
		return nil, ErrInvalidKey
	}
	if bytes.Equal(oldKEK, newKEK) && env.KeyID == newKeyID {
		return nil, ErrRotationRejected
	}

	oldWrapAAD := buildWrapAAD(env.KeyID, aad)
	defer clear(oldWrapAAD)

	dek, err := openGCM(oldKEK, env.WrappedDEK, oldWrapAAD)
	if err != nil {
		return nil, err
	}
	defer clear(dek)
	if len(dek) != KeySize {
		return nil, ErrInvalidEnvelope
	}

	newWrapAAD := buildWrapAAD(newKeyID, aad)
	defer clear(newWrapAAD)

	newWrappedDEK, err := sealGCM(newKEK, dek, newWrapAAD)
	if err != nil {
		return nil, err
	}

	ctCopy := make([]byte, len(env.Ciphertext))
	copy(ctCopy, env.Ciphertext)

	return &Envelope{
		Version:    CurrentVersion,
		KeyID:      newKeyID,
		WrappedDEK: newWrappedDEK,
		Ciphertext: ctCopy,
	}, nil
}

func buildWrapAAD(keyID string, aad []byte) []byte {
	out := make([]byte, 4+len(keyID)+len(aad))
	binary.BigEndian.PutUint32(out[:4], uint32(len(keyID)))
	copy(out[4:], keyID)
	copy(out[4+len(keyID):], aad)
	return out
}

func sealGCM(key, plaintext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, &EnvelopeError{Reason: "init cipher", Err: err}
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, &EnvelopeError{Reason: "init gcm", Err: err}
	}
	nonce := make([]byte, gcmNonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, &EnvelopeError{Reason: "generate nonce", Err: err}
	}
	sealed := gcm.Seal(nonce, nonce, plaintext, aad)
	return sealed, nil
}

func openGCM(key, payload, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, &EnvelopeError{Reason: "init cipher", Err: err}
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, &EnvelopeError{Reason: "init gcm", Err: err}
	}
	if len(payload) < gcmNonceSize+gcm.Overhead() {
		return nil, ErrInvalidEnvelope
	}
	nonce := payload[:gcmNonceSize]
	ct := payload[gcmNonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ct, aad)
	if err != nil {
		return nil, errors.Join(ErrDecryptFailed, err)
	}
	return plaintext, nil
}
