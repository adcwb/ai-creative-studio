package blob

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestS3StorePutGetDeleteAndSigV4(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	var lastAuth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastAuth = r.Header.Get("Authorization")
		if !strings.HasPrefix(lastAuth, "AWS4-HMAC-SHA256 ") || !strings.Contains(lastAuth, "/us-east-1/s3/aws4_request") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Header.Get("x-amz-date") == "" || r.Header.Get("x-amz-content-sha256") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/")
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			objects[key] = body
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case http.MethodHead:
			mu.Lock()
			body, ok := objects[key]
			mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			mu.Lock()
			body, ok := objects[key]
			mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
				spec := strings.TrimPrefix(rng, "bytes=")
				parts := strings.SplitN(spec, "-", 2)
				start, _ := strconv.ParseInt(parts[0], 10, 64)
				end := int64(len(body) - 1)
				if parts[1] != "" {
					end, _ = strconv.ParseInt(parts[1], 10, 64)
				}
				if start < 0 || start >= int64(len(body)) || end < start {
					w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
					return
				}
				if end >= int64(len(body)) {
					end = int64(len(body) - 1)
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(body)))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(body[start : end+1])
				return
			}
			_, _ = w.Write(body)
		case http.MethodDelete:
			mu.Lock()
			delete(objects, key)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	store, err := NewS3Store(S3Config{
		Endpoint:          srv.URL,
		Bucket:            "studio-assets",
		Region:            "",
		AccessKey:         "AKIA_TEST",
		SecretKey:         "SECRET_TEST",
		UsePathStyle:      true,
		AllowLoopbackHTTP: true,
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewS3Store failed: %v", err)
	}

	ctx := context.Background()
	if _, err := store.PutStream(ctx, "../escape.png", bytes.NewReader([]byte("x")), "image/png"); err == nil {
		t.Fatal("expected traversal key to fail")
	}

	payload := []byte("\x89PNG\r\n\x1a\nhello-s3")
	info, err := store.PutStream(ctx, "outputs/ws_demo/tsk_1.png", bytes.NewReader(payload), "image/png")
	if err != nil {
		t.Fatalf("PutStream failed: %v", err)
	}
	if info.SizeBytes != int64(len(payload)) || info.Key != "outputs/ws_demo/tsk_1.png" {
		t.Fatalf("unexpected ObjectInfo: %+v", info)
	}

	rc, err := store.GetStream(ctx, "outputs/ws_demo/tsk_1.png")
	if err != nil {
		t.Fatalf("GetStream failed: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(got, payload) {
		t.Fatalf("GetStream payload mismatch: got %q", got)
	}

	st, err := store.Stat(ctx, "outputs/ws_demo/tsk_1.png")
	if err != nil || st.SizeBytes != int64(len(payload)) {
		t.Fatalf("Stat failed: %v %+v", err, st)
	}
	rrc, rinfo, err := store.GetRange(ctx, "outputs/ws_demo/tsk_1.png", 8, 15)
	if err != nil {
		t.Fatalf("GetRange failed: %v", err)
	}
	part, _ := io.ReadAll(rrc)
	_ = rrc.Close()
	if string(part) != "hello-s3" || rinfo.SizeBytes != int64(len(payload)) {
		t.Fatalf("GetRange mismatch: got %q info=%+v", string(part), rinfo)
	}

	if err := store.Delete(ctx, "outputs/ws_demo/tsk_1.png"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := store.GetStream(ctx, "outputs/ws_demo/tsk_1.png"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist after delete, got %v", err)
	}
}

func TestOpenFromEnvLocalAndS3(t *testing.T) {
	t.Setenv("BLOB_S3_ENDPOINT", "")
	t.Setenv("BLOB_S3_BUCKET", "")
	t.Setenv("BLOB_S3_ACCESS_KEY", "")
	t.Setenv("BLOB_S3_SECRET_KEY", "")
	st, kind, err := OpenFromEnv(t.TempDir())
	if err != nil || kind != "local" || st == nil {
		t.Fatalf("expected local fallback, got kind=%q err=%v", kind, err)
	}

	t.Setenv("BLOB_S3_ENDPOINT", "https://silo.example.internal")
	t.Setenv("BLOB_S3_BUCKET", "studio-media")
	t.Setenv("BLOB_S3_REGION", "")
	t.Setenv("BLOB_S3_ACCESS_KEY", "ak")
	t.Setenv("BLOB_S3_SECRET_KEY", "sk")
	t.Setenv("BLOB_S3_USE_PATH_STYLE", "true")
	st, kind, err = OpenFromEnv(t.TempDir())
	if err != nil || kind != "s3" || st == nil {
		t.Fatalf("expected s3 store, got kind=%q err=%v", kind, err)
	}
}

func TestS3StoreProbeAndCanonicalHost(t *testing.T) {
	if got := canonicalHostForSign(&url.URL{Scheme: "http", Host: "silo.local:80"}); got != "silo.local" {
		t.Fatalf("expected :80 stripped, got %q", got)
	}
	if got := canonicalHostForSign(&url.URL{Scheme: "https", Host: "silo.local:443"}); got != "silo.local" {
		t.Fatalf("expected :443 stripped, got %q", got)
	}
	if got := canonicalHostForSign(&url.URL{Scheme: "http", Host: "minio:9000"}); got != "minio:9000" {
		t.Fatalf("expected :9000 preserved, got %q", got)
	}

	var headStatus int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.URL.Path != "/studio-assets" {
			t.Fatalf("unexpected probe request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(headStatus)
	}))
	defer srv.Close()

	store, err := NewS3Store(S3Config{
		Endpoint:          srv.URL,
		Bucket:            "studio-assets",
		AccessKey:         "AKIA_TEST",
		SecretKey:         "SECRET_TEST",
		UsePathStyle:      true,
		AllowLoopbackHTTP: true,
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewS3Store failed: %v", err)
	}

	headStatus = http.StatusOK
	if err := store.Probe(context.Background()); err != nil {
		t.Fatalf("expected nil on 200 probe, got %v", err)
	}

	headStatus = http.StatusNotFound
	if err := store.Probe(context.Background()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist on 404 probe, got %v", err)
	}

	headStatus = http.StatusForbidden
	err = store.Probe(context.Background())
	var stErr *StatusError
	if !errors.As(err, &stErr) || stErr.StatusCode != http.StatusForbidden || ClassifyError(err) != "access_denied" {
		t.Fatalf("expected 403 StatusError / access_denied, got %v", err)
	}
}
