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

func TestRenderPublishPreservesEditsAndRejectsLateCompletion(t *testing.T) {
	dsn := os.Getenv("STUDIO_POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("requires PostgreSQL test database")
	}
	ctx := context.Background()
	pool, err := OpenPool(ctx, dsn, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
 INSERT INTO editor_projects(id,workspace_id,owner_user_id,dept_id,title) VALUES ('test-render','test','user','dept','Test');
 INSERT INTO ai_tasks(id,idempotency_key,user_id,dept_id,workspace_id,slot_code,payload_json)
 VALUES ('render-first','render-first','user','dept','test','editor.render_mp4','{"extra":{"project_id":"test-render"}}');
 UPDATE editor_projects SET tracks_json='[{"id":"edited"}]' WHERE id='test-render';
 INSERT INTO ai_tasks(id,idempotency_key,user_id,dept_id,workspace_id,slot_code,payload_json)
 VALUES ('render-next','render-next','user','dept','test','editor.render_mp4','{"extra":{"project_id":"test-render"}}');
 UPDATE ai_tasks SET status='succeeded',result_json='{"media_url":"next.mp4"}' WHERE id='render-next';
 UPDATE ai_tasks SET status='succeeded',result_json='{"media_url":"first.mp4"}' WHERE id='render-first';`)
	if err != nil {
		t.Fatal(err)
	}
	var track, url string
	err = tx.QueryRow(ctx, `SELECT tracks_json->0->>'id', last_render_url FROM editor_projects WHERE id='test-render'`).Scan(&track, &url)
	if err != nil || track != "edited" || url != "next.mp4" {
		t.Fatalf("track=%s, url=%s err=%v", track, url, err)
	}
}
