package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"
)

func TestListMigrationsEmbedded(t *testing.T) {
	sub, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		t.Fatalf("fs.Sub failed: %v", err)
	}
	list, err := ListMigrations(sub)
	if err != nil {
		t.Fatalf("ListMigrations on embedded dir failed: %v", err)
	}
	if len(list) != 21 || list[20].Version != "0021_ensure_universal_director_skills.sql" || list[19].Version != "0020_autodl_comfyui_protocol.sql" || list[18].Version != "0019_universal_director_skills.sql" || list[17].Version != "0018_copilot_threads.sql" || list[16].Version != "0017_production_enhancements.sql" || list[15].Version != "0016_task_outputs.sql" || list[0].Version != "0001_iam.sql" || list[7].Version != "0008_avatar.sql" || list[8].Version != "0009_assets.sql" || list[9].Version != "0010_v2_completion_batch1.sql" || list[10].Version != "0011_studio_v2_audit_fixes.sql" || list[11].Version != "0012_image_director_skills.sql" || list[12].Version != "0013_douyin_integration.sql" || list[13].Version != "0014_connector_hub.sql" || list[14].Version != "0015_studio_autopilot_skill.sql" {
		t.Fatalf("expected 21 migrations, got %d", len(list))
	}
}

func TestListMigrationsLexicalOrderAndChecksum(t *testing.T) {
	fsys := fstest.MapFS{
		".gitkeep":        &fstest.MapFile{Data: []byte("")},
		"0002_audit.sql":  &fstest.MapFile{Data: []byte("CREATE TABLE t2(id INT);")},
		"0001_iam.sql":    &fstest.MapFile{Data: []byte("CREATE TABLE t1(id INT);")},
		"notes.txt":       &fstest.MapFile{Data: []byte("ignore me")},
		"0003_assets.sql": &fstest.MapFile{Data: []byte("CREATE TABLE t3(id INT);")},
	}
	list, err := ListMigrations(fsys)
	if err != nil {
		t.Fatalf("ListMigrations failed: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 SQL migrations, got %d", len(list))
	}
	wantOrder := []string{"0001_iam.sql", "0002_audit.sql", "0003_assets.sql"}
	for i, want := range wantOrder {
		if list[i].Version != want {
			t.Fatalf("index %d: got %q, want %q", i, list[i].Version, want)
		}
	}
	sum := sha256.Sum256([]byte("CREATE TABLE t1(id INT);"))
	if list[0].Checksum != hex.EncodeToString(sum[:]) {
		t.Fatalf("checksum mismatch: got %q", list[0].Checksum)
	}
}

func TestListMigrationsRejectsEmptySQLAndNilFS(t *testing.T) {
	if _, err := ListMigrations(nil); !errors.Is(err, ErrInvalidMigration) {
		t.Fatalf("expected ErrInvalidMigration for nil fs, got %v", err)
	}
	fsys := fstest.MapFS{
		"0001_empty.sql": &fstest.MapFile{Data: []byte("   \n\t ")},
	}
	if _, err := ListMigrations(fsys); !errors.Is(err, ErrInvalidMigration) {
		t.Fatalf("expected ErrInvalidMigration for empty SQL, got %v", err)
	}
}

func TestMigrateIntegrationWithPostgres(t *testing.T) {
	dsn := os.Getenv("STUDIO_POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("STUDIO_POSTGRES_TEST_DSN not set; skipping live PostgreSQL migration test")
	}
	ctx := context.Background()
	pool, err := OpenPool(ctx, dsn, 4)
	if err != nil {
		t.Fatalf("OpenPool failed: %v", err)
	}
	defer pool.Close()

	fsys := fstest.MapFS{
		"9999_m1_smoke.sql": &fstest.MapFile{Data: []byte("CREATE TABLE IF NOT EXISTS m1_migration_smoke (id TEXT PRIMARY KEY);")},
	}
	if err := MigrateFS(ctx, pool, fsys); err != nil {
		t.Fatalf("MigrateFS failed: %v", err)
	}
	// Idempotent re-run must succeed.
	if err := MigrateFS(ctx, pool, fsys); err != nil {
		t.Fatalf("idempotent MigrateFS failed: %v", err)
	}
	// Modified SQL with same version must fail checksum check.
	tampered := fstest.MapFS{
		"9999_m1_smoke.sql": &fstest.MapFile{Data: []byte("CREATE TABLE IF NOT EXISTS m1_migration_smoke (id INT PRIMARY KEY);")},
	}
	if err := MigrateFS(ctx, pool, tampered); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch, got %v", err)
	}
	_, _ = pool.Exec(ctx, `DROP TABLE IF EXISTS m1_migration_smoke`)
	_, _ = pool.Exec(ctx, `DELETE FROM schema_migrations WHERE version = '9999_m1_smoke.sql'`)
}
