package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/postgres"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/deployconfig"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

func runMigrateMedia(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("migrate-media", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "scan and report legacy URLs without updating database or uploading objects")
	pruneDeadS3 := fs.Bool("prune-dead-s3", true, "clear unresolvable legacy s3:// URIs whose blobs do not exist")
	mirrorExternal := fs.Bool("mirror-external", true, "download live external http(s) URLs into blob store")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := deployconfig.Load(); err != nil {
		return err
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return postgres.ErrMissingDatabaseURL
	}
	dataDir := strings.TrimSpace(os.Getenv("DATA_DIR"))
	if dataDir == "" {
		dataDir = "./data"
	}
	blobStore, blobBackend, err := blob.OpenFromEnv(filepath.Join(dataDir, "blobs"))
	if err != nil {
		return fmt.Errorf("open blob store: %w", err)
	}

	httpClient := &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return netguard.ValidateOutboundEndpoint(req.URL.String())
		},
	}
	opts := postgres.MediaMigrationOptions{
		DryRun:         *dryRun,
		PruneDeadS3:    *pruneDeadS3,
		MirrorExternal: *mirrorExternal,
	}
	rewriter := buildMediaURLRewriter(blobStore, blobBackend, httpClient, opts)

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	pool, err := postgres.OpenPool(runCtx, dsn, 4)
	if err != nil {
		return err
	}
	defer pool.Close()

	report, err := postgres.MigrateLegacyMedia(runCtx, pool, opts, rewriter)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(stdout, string(encoded))
	return nil
}

func candidateKeysFromS3URI(raw string) []string {
	rest := strings.TrimSpace(strings.TrimPrefix(raw, "s3://"))
	if rest == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(k string) {
		clean := strings.TrimLeft(strings.TrimSpace(k), "/")
		if clean != "" && !seen[clean] {
			seen[clean] = true
			out = append(out, clean)
		}
	}
	if _, afterBucket, ok := strings.Cut(rest, "/"); ok {
		add(afterBucket)
		add(strings.TrimPrefix(afterBucket, "studio/"))
	}
	add(rest)
	return out
}

func extForMigrationContentType(ct string) string {
	lower := strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	switch lower {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/png":
		return ".png"
	case "video/mp4":
		return ".mp4"
	case "audio/mpeg":
		return ".mp3"
	case "audio/wav", "audio/x-wav", "audio/wave":
		return ".wav"
	case "audio/ogg":
		return ".ogg"
	default:
		return ".bin"
	}
}

func buildMediaURLRewriter(
	blobStore blob.Store,
	blobBackend string,
	httpClient *http.Client,
	opts postgres.MediaMigrationOptions,
) postgres.MediaURLRewriter {
	return func(ctx context.Context, _ string, rawURL string) (string, string, string, string) {
		trimmed := strings.TrimSpace(rawURL)
		if trimmed == "" || strings.HasPrefix(trimmed, "/api/v1/media/") || strings.HasPrefix(trimmed, "data:") {
			return trimmed, "", "", "unchanged"
		}
		if strings.HasPrefix(trimmed, "s3://") {
			if blobStore != nil {
				for _, cand := range candidateKeysFromS3URI(trimmed) {
					if _, err := blobStore.Stat(ctx, cand); err == nil {
						return "/api/v1/media/" + cand, cand, blobBackend, "s3_migrated"
					}
				}
			}
			if opts.PruneDeadS3 {
				return "", "", "", "s3_pruned"
			}
			return trimmed, "", "", "s3_unresolved"
		}
		if opts.MirrorExternal && (strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://")) {
			if blobStore == nil {
				return trimmed, "", "", "unchanged"
			}
			if err := netguard.ValidateOutboundEndpoint(trimmed); err != nil {
				return trimmed, "", "", "external_expired"
			}
			client := httpClient
			if client == nil {
				client = &http.Client{Timeout: 60 * time.Second}
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, trimmed, nil)
			if err != nil {
				return trimmed, "", "", "external_expired"
			}
			resp, err := client.Do(req)
			if err != nil {
				return trimmed, "", "", "external_expired"
			}
			const maxBytes = 64 << 20
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
			_ = resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode >= 300 || readErr != nil || len(body) == 0 || len(body) > maxBytes {
				return trimmed, "", "", "external_expired"
			}
			ct := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
			if ct == "" || ct == "application/octet-stream" {
				ct = http.DetectContentType(body)
			}
			sum := sha256.Sum256(body)
			key := "outputs/migrated/" + hex.EncodeToString(sum[:8]) + extForMigrationContentType(ct)
			if !opts.DryRun {
				if _, statErr := blobStore.Stat(ctx, key); statErr != nil {
					if _, putErr := blobStore.PutStream(ctx, key, bytes.NewReader(body), ct); putErr != nil {
						return trimmed, "", "", "external_expired"
					}
				}
			}
			return "/api/v1/media/" + key, key, blobBackend, "external_mirrored"
		}
		return trimmed, "", "", "unchanged"
	}
}
