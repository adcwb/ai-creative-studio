package blob

import (
	"bytes"
	"context"
	"io"
	"testing"
)

func TestLocalBlobStoreStreamingAndTraversalGuard(t *testing.T) {
	store, err := NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalStore failed: %v", err)
	}
	ctx := context.Background()

	if _, err := store.PutStream(ctx, "../escape.txt", bytes.NewBufferString("nope"), "text/plain"); err == nil {
		t.Fatal("expected traversal path to be rejected")
	}

	payload := []byte("studio-binary-blob")
	info, err := store.PutStream(ctx, "assets/demo/logo.png", bytes.NewReader(payload), "image/png")
	if err != nil || info.SizeBytes != int64(len(payload)) {
		t.Fatalf("PutStream failed: %v %+v", err, info)
	}

	rc, err := store.GetStream(ctx, "assets/demo/logo.png")
	if err != nil {
		t.Fatalf("GetStream failed: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(got, payload) {
		t.Fatalf("blob mismatch: got %q", got)
	}
	if err := store.Delete(ctx, "assets/demo/logo.png"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
}
