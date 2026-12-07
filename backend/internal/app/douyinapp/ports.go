package douyinapp

import (
	"context"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/douyin"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

// Runner executes douyin-open-cli subcommands under an isolated per-user auth directory.
type Runner interface {
	BinaryStatus(ctx context.Context) (installed bool, binPath string, version string, skillInstalled bool, skillPath string, writePublishReady bool)
	AuthStatus(ctx context.Context, userSegment string) (douyin.StatusReport, error)
	BeginAuth(ctx context.Context, userSegment string, force bool) (douyin.AuthBeginResult, error)
	CompleteAuth(ctx context.Context, userSegment string) (douyin.AuthCompleteResult, error)
	Logout(ctx context.Context, userSegment string) error
	ListVideos(ctx context.Context, userSegment string, count int, cursor int64) (douyin.VideoListResult, error)
	ListFavorites(ctx context.Context, userSegment string, count int, cursor int64) (douyin.VideoListResult, error)
	ExtractVideoText(ctx context.Context, userSegment string, itemID string) (douyin.VideoTextResult, error)
}

// Installer queries official release metadata and installs/updates douyin-open-cli with SHA-256 verification.
type Installer interface {
	CheckLatestVersion(ctx context.Context) (string, error)
	InstallOrUpdate(ctx context.Context) (version string, binPath string, skillPath string, err error)
}

// AuditWriter records administrative CLI installation or configuration actions.
type AuditWriter interface {
	WriteAuditLog(ctx context.Context, entry iam.AuditLogEntry) error
}

// IDGenerator produces opaque identifiers for audit records.
type IDGenerator interface {
	NewToken() (string, error)
}
