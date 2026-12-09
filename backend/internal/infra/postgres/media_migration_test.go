package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func testMediaRewriter(_ context.Context, _, rawURL string) (string, string, string, string) {
	switch {
	case strings.HasPrefix(rawURL, "/api/v1/media/"):
		return rawURL, "", "", "unchanged"
	case rawURL == "s3://studio/outputs/ws_1/existing.png":
		return "/api/v1/media/outputs/ws_1/existing.png", "outputs/ws_1/existing.png", "s3", "s3_migrated"
	case strings.HasPrefix(rawURL, "s3://"):
		return "", "", "", "s3_pruned"
	case strings.HasPrefix(rawURL, "https://expired.example/"):
		return rawURL, "", "", "external_expired"
	case strings.HasPrefix(rawURL, "https://"):
		return "/api/v1/media/outputs/migrated/abc123.png", "outputs/migrated/abc123.png", "s3", "external_mirrored"
	default:
		return rawURL, "", "", "unchanged"
	}
}

func TestRewriteTaskResultJSONAndIdempotency(t *testing.T) {
	ctx := context.Background()
	raw := []byte(`{"media_url":"https://oss.example/live.png","output_url":"https://oss.example/live.png","storage_backend":"upstream_fallback"}`)
	next, changed, rep, err := RewriteTaskResultJSON(ctx, raw, "ws_1", "tsk_1", testMediaRewriter)
	if err != nil || !changed || rep.ExternalMirrored != 2 {
		t.Fatalf("unexpected task rewrite: changed=%v rep=%+v err=%v", changed, rep, err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(next, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["media_url"] != "/api/v1/media/outputs/migrated/abc123.png" || parsed["storage_backend"] != "s3" || parsed["storage_key"] != "outputs/migrated/abc123.png" {
		t.Fatalf("unexpected rewritten task json: %+v", parsed)
	}

	// Second pass must be a no-op
	_, changed2, rep2, err := RewriteTaskResultJSON(ctx, next, "ws_1", "tsk_1", testMediaRewriter)
	if err != nil || changed2 || rep2.ExternalMirrored != 0 {
		t.Fatalf("expected idempotent second pass, changed=%v rep=%+v err=%v", changed2, rep2, err)
	}

	// Dead s3:// pruned, expired URLs counted but untouched
	dead := []byte(`{"media_url":"s3://studio/outputs/ws_1/missing.bin","output_url":"https://expired.example/403.png"}`)
	nextDead, changedDead, repDead, err := RewriteTaskResultJSON(ctx, dead, "ws_1", "tsk_2", testMediaRewriter)
	if err != nil || !changedDead || repDead.S3Pruned != 1 || repDead.ExternalExpired != 1 {
		t.Fatalf("unexpected dead/expired handling: changed=%v rep=%+v err=%v next=%s", changedDead, repDead, err, string(nextDead))
	}
}

func TestRewriteCanvasEditorAndDramaJSON(t *testing.T) {
	ctx := context.Background()

	canvasRaw := []byte(`{"original_asset_url":"s3://studio/assets/poster-base-default.png","asset_url":"s3://studio/outputs/ws_1/existing.png","layers":[{"id":"l1","kind":"logo","asset_url":"https://cdn.example/logo.png"}]}`)
	canvasOut, changed, rep, err := RewriteCanvasNodeJSON(ctx, canvasRaw, "brd_1", "cnd_1", testMediaRewriter)
	if err != nil || !changed || rep.S3Pruned != 1 || rep.S3Migrated != 1 || rep.ExternalMirrored != 1 {
		t.Fatalf("unexpected canvas rewrite: changed=%v rep=%+v err=%v out=%s", changed, rep, err, string(canvasOut))
	}

	editorRaw := []byte(`[{"id":"v1","clips":[{"id":"c1","media_url":"s3://studio/outputs/ws_1/existing.png"},{"id":"c2","media_url":"s3://studio/v2.mp4"}]}]`)
	editorOut, changed, rep, err := RewriteEditorTracksJSON(ctx, editorRaw, "ed_1", testMediaRewriter)
	if err != nil || !changed || rep.S3Migrated != 1 || rep.S3Pruned != 1 {
		t.Fatalf("unexpected editor rewrite: changed=%v rep=%+v err=%v out=%s", changed, rep, err, string(editorOut))
	}

	shotsRaw := []byte(`[{"id":"cand_1","media_url":"https://oss.example/shot.png"}]`)
	shotsOut, changed, rep, err := RewriteDramaCandidatesJSON(ctx, shotsRaw, "shot_1", testMediaRewriter)
	if err != nil || !changed || rep.ExternalMirrored != 1 {
		t.Fatalf("unexpected drama shot rewrite: changed=%v rep=%+v err=%v out=%s", changed, rep, err, string(shotsOut))
	}

	refsRaw := []byte(`["s3://studio/dead.png","https://oss.example/ref.png","/api/v1/media/assets/keep.png"]`)
	refsOut, changed, rep, err := RewriteStringListJSON(ctx, refsRaw, "ser_1/da_1", testMediaRewriter)
	if err != nil || !changed || rep.S3Pruned != 1 || rep.ExternalMirrored != 1 {
		t.Fatalf("unexpected ref_image_urls rewrite: changed=%v rep=%+v err=%v out=%s", changed, rep, err, string(refsOut))
	}
	var refsParsed []string
	if err := json.Unmarshal(refsOut, &refsParsed); err != nil || len(refsParsed) != 2 {
		t.Fatalf("expected pruned dead entry removed, got %v err=%v", refsParsed, err)
	}
}
