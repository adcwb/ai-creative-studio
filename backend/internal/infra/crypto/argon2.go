// Package crypto implements Argon2id password hashing and cryptographically random token generation.
package crypto

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	minArgonMemory      uint32 = 1024
	maxArgonMemory      uint32 = 524288
	minArgonIterations  uint32 = 1
	maxArgonIterations  uint32 = 16
	minArgonParallelism uint8  = 1
	maxArgonParallelism uint8  = 16
	minSaltLen                 = 8
	maxSaltLen                 = 64
	minKeyLen                  = 16
	maxKeyLen                  = 64
)

var (
	ErrInvalidPassword = errors.New("crypto: password must not be empty")
	ErrInvalidParams   = errors.New("crypto: invalid argon2id parameters")
	ErrInvalidHash     = errors.New("crypto: invalid argon2id PHC hash format")
)

// Argon2Params defines Argon2id cost and output sizes.
type Argon2Params struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	SaltLength  uint32
	KeyLength   uint32
}

// DefaultArgon2Params returns OWASP-aligned Argon2id defaults (64 MiB, t=3, p=2, 16B salt, 32B key).
func DefaultArgon2Params() Argon2Params {
	return Argon2Params{
		Memory:      64 * 1024,
		Iterations:  3,
		Parallelism: 2,
		SaltLength:  16,
		KeyLength:   32,
	}
}

// Argon2Hasher hashes and verifies passwords using Argon2id PHC strings.
type Argon2Hasher struct {
	params Argon2Params
}

// NewArgon2Hasher creates an Argon2id hasher with DefaultArgon2Params.
func NewArgon2Hasher() *Argon2Hasher {
	return &Argon2Hasher{params: DefaultArgon2Params()}
}

// NewArgon2HasherWithParams creates an Argon2id hasher after validating parameter bounds.
func NewArgon2HasherWithParams(p Argon2Params) (*Argon2Hasher, error) {
	if err := validateParams(p); err != nil {
		return nil, err
	}
	return &Argon2Hasher{params: p}, nil
}

func validateParams(p Argon2Params) error {
	if p.Memory < minArgonMemory || p.Memory > maxArgonMemory {
		return ErrInvalidParams
	}
	if p.Iterations < minArgonIterations || p.Iterations > maxArgonIterations {
		return ErrInvalidParams
	}
	if p.Parallelism < minArgonParallelism || p.Parallelism > maxArgonParallelism {
		return ErrInvalidParams
	}
	if int(p.SaltLength) < minSaltLen || int(p.SaltLength) > maxSaltLen {
		return ErrInvalidParams
	}
	if int(p.KeyLength) < minKeyLen || int(p.KeyLength) > maxKeyLen {
		return ErrInvalidParams
	}
	return nil
}

// Hash derives a PHC-formatted $argon2id$v=19$m=...,t=...,p=...$<salt>$<key> string.
func (h *Argon2Hasher) Hash(password string) (string, error) {
	if password == "" {
		return "", ErrInvalidPassword
	}
	if err := validateParams(h.params); err != nil {
		return "", err
	}

	salt := make([]byte, h.params.SaltLength)
	defer clear(salt)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", fmt.Errorf("crypto: generate salt: %w", err)
	}

	pw := []byte(password)
	defer clear(pw)

	key := argon2.IDKey(pw, salt, h.params.Iterations, h.params.Memory, h.params.Parallelism, h.params.KeyLength)
	defer clear(key)

	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Key := base64.RawStdEncoding.EncodeToString(key)

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, h.params.Memory, h.params.Iterations, h.params.Parallelism, b64Salt, b64Key), nil
}

// Verify checks password against an encoded Argon2id PHC string in constant time.
func (h *Argon2Hasher) Verify(password, encodedHash string) (bool, error) {
	if password == "" {
		return false, ErrInvalidPassword
	}
	params, salt, expectedKey, err := decodePHC(encodedHash)
	if err != nil {
		return false, err
	}
	defer clear(salt)
	defer clear(expectedKey)

	pw := []byte(password)
	defer clear(pw)

	derived := argon2.IDKey(pw, salt, params.Iterations, params.Memory, params.Parallelism, params.KeyLength)
	defer clear(derived)

	return subtle.ConstantTimeCompare(derived, expectedKey) == 1, nil
}

func decodePHC(encoded string) (Argon2Params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return Argon2Params{}, nil, nil, ErrInvalidHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return Argon2Params{}, nil, nil, ErrInvalidHash
	}

	var p Argon2Params
	for _, kv := range strings.Split(parts[3], ",") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return Argon2Params{}, nil, nil, ErrInvalidHash
		}
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return Argon2Params{}, nil, nil, ErrInvalidHash
		}
		switch k {
		case "m":
			p.Memory = uint32(n)
		case "t":
			p.Iterations = uint32(n)
		case "p":
			if n > uint64(maxArgonParallelism) {
				return Argon2Params{}, nil, nil, ErrInvalidHash
			}
			p.Parallelism = uint8(n)
		default:
			return Argon2Params{}, nil, nil, ErrInvalidHash
		}
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return Argon2Params{}, nil, nil, ErrInvalidHash
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		clear(salt)
		return Argon2Params{}, nil, nil, ErrInvalidHash
	}

	p.SaltLength = uint32(len(salt))
	p.KeyLength = uint32(len(key))
	if err := validateParams(p); err != nil {
		clear(salt)
		clear(key)
		return Argon2Params{}, nil, nil, ErrInvalidHash
	}
	return p, salt, key, nil
}

// RandomToken generates a URL-safe random token backed by crypto/rand.
func RandomToken(numBytes int) (string, error) {
	if numBytes < 16 || numBytes > 128 {
		return "", errors.New("crypto: token length must be between 16 and 128 bytes")
	}
	buf := make([]byte, numBytes)
	defer clear(buf)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("crypto: generate random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
