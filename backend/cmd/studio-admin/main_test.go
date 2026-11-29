package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/crypto"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/postgres"
)

type fakeBootstrapStore struct {
	called   bool
	users    int
	lastIn   postgres.BootstrapAdminInput
	returnID string
}

func (f *fakeBootstrapStore) BootstrapAdmin(_ context.Context, input postgres.BootstrapAdminInput) (*iam.User, error) {
	f.called = true
	f.lastIn = input
	if f.users > 0 {
		return nil, postgres.ErrAlreadyInitialized
	}
	f.users++
	return &iam.User{
		ID:           f.returnID,
		Email:        input.Email,
		DisplayName:  input.DisplayName,
		IsSuperAdmin: true,
	}, nil
}

func TestStudioAdminCLIDispatch(t *testing.T) {
	var out, errOut bytes.Buffer

	if err := runCLI(context.Background(), []string{"help"}, nil, &out, &errOut); err != nil {
		t.Fatalf("help failed: %v", err)
	}

	if err := runCLI(context.Background(), nil, nil, &out, &errOut); err == nil {
		t.Fatal("missing subcommand should fail")
	}

	if err := runCLI(context.Background(), []string{"unknown"}, nil, &out, &errOut); !errors.Is(err, errUnknownCommand) {
		t.Fatalf("expected errUnknownCommand, got %v", err)
	}

	t.Setenv("DATABASE_URL", "")
	if err := runCLI(context.Background(), []string{"migrate"}, nil, &out, &errOut); !errors.Is(err, postgres.ErrMissingDatabaseURL) {
		t.Fatalf("migrate without DATABASE_URL expected ErrMissingDatabaseURL, got %v", err)
	}

	// rotate-kek requires --new-key-id, KEK, and DATABASE_URL
	if err := runCLI(context.Background(), []string{"rotate-kek"}, nil, &out, &errOut); !errors.Is(err, errInvalidArgument) {
		t.Fatalf("expected errInvalidArgument for missing --new-key-id, got %v", err)
	}
	t.Setenv("STUDIO_KEK_BASE64", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x07}, 32)))
	if err := runCLI(context.Background(), []string{"rotate-kek", "--new-key-id", "v2"}, nil, &out, &errOut); !errors.Is(err, postgres.ErrMissingDatabaseURL) {
		t.Fatalf("expected ErrMissingDatabaseURL on rotate-kek without DATABASE_URL, got %v", err)
	}
}

func TestStudioAdminBootstrapAdminExecutionAndRefusal(t *testing.T) {
	var out, errOut bytes.Buffer
	store := &fakeBootstrapStore{returnID: "usr_root_admin"}

	// Rejects missing password env/stdin
	t.Setenv("STUDIO_ADMIN_PASSWORD", "")
	err := runBootstrapAdmin(context.Background(), []string{
		"--email", "admin@corp.test",
		"--display-name", "Admin",
	}, nil, &out, &errOut, store)
	if !errors.Is(err, errInvalidArgument) || store.called {
		t.Fatalf("expected errInvalidArgument when password missing, got %v", err)
	}

	// Rejects short password (<12 bytes)
	err = runBootstrapAdmin(context.Background(), []string{
		"--email", "admin@corp.test",
		"--display-name", "Admin",
		"--password-stdin",
	}, strings.NewReader("too-short\n"), &out, &errOut, store)
	if err == nil || store.called {
		t.Fatalf("expected validation error for short password, got %v", err)
	}

	// Valid empty-DB bootstrap via stdin succeeds, hashes password via Argon2id, and does not echo secret
	out.Reset()
	err = runBootstrapAdmin(context.Background(), []string{
		"--email", "Admin@Corp.Test",
		"--display-name", "系统管理员",
		"--employee-no", "EMP001",
		"--password-stdin",
	}, strings.NewReader("super-secret-bootstrap-2026\n"), &out, &errOut, store)
	if err != nil {
		t.Fatalf("expected bootstrap success, got %v", err)
	}
	if !store.called || store.lastIn.Email != "admin@corp.test" {
		t.Fatalf("unexpected bootstrap store input: %+v", store.lastIn)
	}
	if !strings.HasPrefix(store.lastIn.PasswordHash, "$argon2id$v=19$") {
		t.Fatalf("expected Argon2id PHC hash, got %q", store.lastIn.PasswordHash)
	}
	ok, verifyErr := crypto.NewArgon2Hasher().Verify("super-secret-bootstrap-2026", store.lastIn.PasswordHash)
	if verifyErr != nil || !ok {
		t.Fatalf("Argon2id hash verification failed: ok=%v err=%v", ok, verifyErr)
	}
	if strings.Contains(out.String(), "super-secret-bootstrap-2026") || strings.Contains(out.String(), "$argon2id$") {
		t.Fatalf("stdout leaked sensitive password or hash: %s", out.String())
	}

	// Second bootstrap on non-empty DB MUST refuse with ErrAlreadyInitialized
	t.Setenv("STUDIO_ADMIN_PASSWORD", "another-valid-password-2026")
	err = runBootstrapAdmin(context.Background(), []string{
		"--email", "admin2@corp.test",
		"--display-name", "Admin 2",
	}, nil, &out, &errOut, store)
	if !errors.Is(err, postgres.ErrAlreadyInitialized) {
		t.Fatalf("expected ErrAlreadyInitialized on non-empty DB, got %v", err)
	}
}
