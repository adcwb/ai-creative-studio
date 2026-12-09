package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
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
	if err := runCLI(context.Background(), []string{"migrate-media"}, nil, &out, &errOut); !errors.Is(err, postgres.ErrMissingDatabaseURL) {
		t.Fatalf("migrate-media without DATABASE_URL expected ErrMissingDatabaseURL, got %v", err)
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

func TestBuildMediaURLRewriter(t *testing.T) {
	ctx := context.Background()
	store, err := blob.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.PutStream(ctx, "outputs/ws_1/existing.png", strings.NewReader("\x89PNG\r\n\x1a\nok"), "image/png"); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/live.png" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nlive-image"))
			return
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	rewriter := buildMediaURLRewriter(store, "local", srv.Client(), postgres.MediaMigrationOptions{
		DryRun:         false,
		PruneDeadS3:    true,
		MirrorExternal: true,
	})

	// 1. Existing blob behind legacy s3:// URI is upgraded
	u1, k1, b1, st1 := rewriter(ctx, "ws_1", "s3://studio/outputs/ws_1/existing.png")
	if st1 != "s3_migrated" || u1 != "/api/v1/media/outputs/ws_1/existing.png" || k1 != "outputs/ws_1/existing.png" || b1 != "local" {
		t.Fatalf("unexpected existing s3 rewrite: u=%q k=%q b=%q st=%q", u1, k1, b1, st1)
	}

	// 2. Dead s3:// URI with no object is pruned
	u2, _, _, st2 := rewriter(ctx, "ws_1", "s3://studio/assets/poster-base-default.png")
	if st2 != "s3_pruned" || u2 != "" {
		t.Fatalf("expected dead s3 pruned, got u=%q st=%q", u2, st2)
	}

	// 3. Live HTTP URL is mirrored and content-addressed
	u3, k3, _, st3 := rewriter(ctx, "ws_1", srv.URL+"/live.png")
	if st3 != "external_mirrored" || !strings.HasPrefix(u3, "/api/v1/media/outputs/migrated/") || !strings.HasSuffix(u3, ".png") {
		t.Fatalf("expected external mirrored, got u=%q k=%q st=%q", u3, k3, st3)
	}
	if _, statErr := store.Stat(ctx, k3); statErr != nil {
		t.Fatalf("expected mirrored blob persisted in store: %v", statErr)
	}

	// 4. Expired 403 HTTP URL is flagged external_expired and left untouched
	u4, _, _, st4 := rewriter(ctx, "ws_1", srv.URL+"/expired.png")
	if st4 != "external_expired" || u4 != srv.URL+"/expired.png" {
		t.Fatalf("expected external_expired, got u=%q st=%q", u4, st4)
	}
}
