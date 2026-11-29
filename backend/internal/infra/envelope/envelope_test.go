package envelope

import (
	"bytes"
	"encoding/base64"
	"errors"
	"testing"
)

func testKey(b byte) []byte {
	return bytes.Repeat([]byte{b}, KeySize)
}

func TestEnvelopeEncryptDecryptRoundtrip(t *testing.T) {
	kek := testKey(0xA1)
	aad := []byte("provider:openai|field:api_key")
	plaintext := []byte("sk-synthetic-secret-credential-value")

	env, err := Encrypt(kek, "kek-v1", plaintext, aad)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if env.Version != CurrentVersion || env.KeyID != "kek-v1" {
		t.Fatalf("unexpected envelope metadata: %+v", env)
	}
	if bytes.Contains(env.Ciphertext, plaintext) {
		t.Fatal("plaintext appeared in ciphertext")
	}

	got, err := Decrypt(Keyring{"kek-v1": kek}, env, aad)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("plaintext mismatch: got %q, want %q", got, plaintext)
	}
}

func TestEnvelopeRejectsWrongAADTamperAndWrongKEK(t *testing.T) {
	kek1 := testKey(0x11)
	kek2 := testKey(0x22)
	aad := []byte("record-1")
	plaintext := []byte("sensitive-secret")

	env, err := Encrypt(kek1, "k1", plaintext, aad)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	// Wrong AAD must fail.
	if _, err := Decrypt(Keyring{"k1": kek1}, env, []byte("record-2")); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("wrong AAD should fail with ErrDecryptFailed, got %v", err)
	}

	// Wrong KEK must fail.
	if _, err := Decrypt(Keyring{"k1": kek2}, env, aad); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("wrong KEK should fail with ErrDecryptFailed, got %v", err)
	}

	// Unknown KeyID must fail.
	if _, err := Decrypt(Keyring{"k2": kek1}, env, aad); !errors.Is(err, ErrUnknownKeyID) {
		t.Fatalf("unknown key ID should fail with ErrUnknownKeyID, got %v", err)
	}

	// Tampered ciphertext must fail.
	tamperedCT := &Envelope{
		Version:    env.Version,
		KeyID:      env.KeyID,
		WrappedDEK: append([]byte(nil), env.WrappedDEK...),
		Ciphertext: append([]byte(nil), env.Ciphertext...),
	}
	tamperedCT.Ciphertext[len(tamperedCT.Ciphertext)-1] ^= 0xFF
	if _, err := Decrypt(Keyring{"k1": kek1}, tamperedCT, aad); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("tampered ciphertext should fail, got %v", err)
	}

	// Tampered wrapped DEK must fail.
	tamperedDEK := &Envelope{
		Version:    env.Version,
		KeyID:      env.KeyID,
		WrappedDEK: append([]byte(nil), env.WrappedDEK...),
		Ciphertext: append([]byte(nil), env.Ciphertext...),
	}
	tamperedDEK.WrappedDEK[len(tamperedDEK.WrappedDEK)-1] ^= 0xFF
	if _, err := Decrypt(Keyring{"k1": kek1}, tamperedDEK, aad); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("tampered wrapped DEK should fail, got %v", err)
	}

	// Swapped KeyID without rewrapping must fail because KeyID is bound into wrap AAD.
	swappedKeyID := &Envelope{
		Version:    env.Version,
		KeyID:      "k2",
		WrappedDEK: env.WrappedDEK,
		Ciphertext: env.Ciphertext,
	}
	if _, err := Decrypt(Keyring{"k2": kek1}, swappedKeyID, aad); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("key_id swap should fail wrap AAD check, got %v", err)
	}
}

func TestEnvelopeRotateKEKWithoutExposingPlaintext(t *testing.T) {
	oldKEK := testKey(0x31)
	newKEK := testKey(0x42)
	aad := []byte("tenant:t1|slot:image")
	plaintext := []byte("api-token-for-rotation-test")

	env, err := Encrypt(oldKEK, "v1", plaintext, aad)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	rotated, err := Rotate(Keyring{"v1": oldKEK}, newKEK, "v2", env, aad)
	if err != nil {
		t.Fatalf("Rotate failed: %v", err)
	}
	if rotated.KeyID != "v2" {
		t.Fatalf("expected new KeyID v2, got %q", rotated.KeyID)
	}
	if !bytes.Equal(rotated.Ciphertext, env.Ciphertext) {
		t.Fatal("rotation should re-wrap DEK without altering ciphertext")
	}
	if bytes.Equal(rotated.WrappedDEK, env.WrappedDEK) {
		t.Fatal("rotated wrapped DEK should differ from original")
	}

	// Old keyring alone cannot decrypt rotated envelope.
	if _, err := Decrypt(Keyring{"v1": oldKEK}, rotated, aad); !errors.Is(err, ErrUnknownKeyID) {
		t.Fatalf("old keyring should not decrypt v2 envelope, got %v", err)
	}

	// New keyring decrypts original plaintext cleanly.
	got, err := Decrypt(Keyring{"v2": newKEK}, rotated, aad)
	if err != nil {
		t.Fatalf("Decrypt after rotation failed: %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("plaintext mismatch after rotation: got %q", got)
	}

	// Rotating with identical key and keyID must be rejected.
	if _, err := Rotate(Keyring{"v1": oldKEK}, oldKEK, "v1", env, aad); !errors.Is(err, ErrRotationRejected) {
		t.Fatalf("identical key rotation should be rejected, got %v", err)
	}
}

func TestEnvelopeRejectsInvalidKeyLengthsAndLoadKEK(t *testing.T) {
	if _, err := Encrypt([]byte("short"), "v1", []byte("hi"), nil); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("short KEK accepted: %v", err)
	}
	if _, err := Encrypt(testKey(0x01), "", []byte("hi"), nil); !errors.Is(err, ErrInvalidKeyID) {
		t.Fatalf("empty keyID accepted: %v", err)
	}
	if _, err := Decrypt(Keyring{"v1": []byte("short")}, &Envelope{Version: 1, KeyID: "v1", WrappedDEK: []byte{1}, Ciphertext: []byte{1}}, nil); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("short keyring key accepted: %v", err)
	}
	if _, err := Rotate(Keyring{"v1": testKey(0x01)}, []byte("short"), "v2", &Envelope{Version: 1, KeyID: "v1", WrappedDEK: []byte{1}, Ciphertext: []byte{1}}, nil); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("short newKEK in Rotate accepted: %v", err)
	}

	want := testKey(0x55)
	t.Setenv("STUDIO_KEK_BASE64", base64.StdEncoding.EncodeToString(want))
	t.Setenv("MODEL_CONFIG_KEK_BASE64", "")
	got, err := LoadKEK()
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("LoadKEK failed: %v", err)
	}
}
