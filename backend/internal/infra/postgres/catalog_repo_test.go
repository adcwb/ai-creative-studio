package postgres

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/envelope"
)

func TestEmbedded0002CatalogAnd0003AgenticSQL(t *testing.T) {
	sub, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	rawCat, err := fs.ReadFile(sub, "0002_catalog.sql")
	if err != nil {
		t.Fatalf("read 0002_catalog.sql: %v", err)
	}
	catSQL := string(rawCat)
	for _, tbl := range []string{
		"ai_providers", "compute_nodes", "ai_models", "ai_model_capabilities",
		"ai_slot_bindings", "ai_tasks", "ai_usage_ledger",
	} {
		if !strings.Contains(catSQL, "CREATE TABLE IF NOT EXISTS "+tbl) {
			t.Errorf("0002_catalog.sql missing table %s", tbl)
		}
	}
	for _, slot := range []string{"copilot.planner", "canvas.image_hq", "avatar.lipsync_hd"} {
		if !strings.Contains(catSQL, slot) {
			t.Errorf("0002_catalog.sql missing slot seed %s", slot)
		}
	}

	rawAgent, err := fs.ReadFile(sub, "0003_agentic.sql")
	if err != nil {
		t.Fatalf("read 0003_agentic.sql: %v", err)
	}
	agentSQL := string(rawAgent)
	for _, tbl := range []string{
		"agent_skills", "agent_skill_versions", "agent_mcp_servers", "agent_copilot_runs", "agent_interrupts", "agent_checkpoints",
	} {
		if !strings.Contains(agentSQL, "CREATE TABLE IF NOT EXISTS "+tbl) {
			t.Errorf("0003_agentic.sql missing table %s", tbl)
		}
	}
}

func TestCatalogRepo_LivePostgreSQL(t *testing.T) {
	dsn := os.Getenv("STUDIO_POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("STUDIO_POSTGRES_TEST_DSN not set; skipping live PostgreSQL catalog integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := OpenPool(ctx, dsn, 4)
	if err != nil {
		t.Fatalf("OpenPool failed: %v", err)
	}
	defer pool.Close()

	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}

	cipher, err := envelope.NewJSONCipher("k1", make([]byte, envelope.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	repo := NewCatalogRepo(pool)
	svc := catalogapp.NewService(repo, cipher, nil, nil, testSeqIDGen{})
	admin := iam.SubjectContext{
		UserID: "usr_pg_admin",
		Access: iam.EffectiveAccess{IsSuperAdmin: true, PermissionSet: map[string]bool{"avatar:studio:full_control": true}},
	}
	p, err := svc.CreateProvider(ctx, admin, catalogapp.CreateProviderInput{
		ProviderCode: "pg-test-" + time.Now().Format("150405"),
		DisplayName:  "PG Test Provider",
		Protocol:     catalog.ProtocolOpenAIChat,
		BaseURL:      "https://api.example.com/v1",
		APIKey:       "sk-live-test",
	})
	if err != nil {
		t.Fatalf("CreateProvider failed: %v", err)
	}
	_ = svc.DeleteProvider(ctx, admin, p.ID)
}

type testSeqIDGen struct{}

func (testSeqIDGen) NewToken() (string, error) {
	return time.Now().UTC().Format("20060102150405.000000"), nil
}
