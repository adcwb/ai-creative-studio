package connectorapp

import (
	"context"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

// Driver abstracts a concrete platform CLI connector (e.g. douyin, feishu, xiaohongshu).
type Driver interface {
	Meta() connector.Meta
	Status(ctx context.Context, userSegment string, cfg connector.ConfigState) (connector.StatusReport, error)
	InstallOrUpgrade(ctx context.Context, cfg connector.ConfigState) (connector.StatusReport, error)
	BeginAuth(ctx context.Context, userSegment string, cfg connector.ConfigState, in connector.AuthBeginInput) (connector.AuthBeginResult, error)
	CompleteAuth(ctx context.Context, userSegment string, cfg connector.ConfigState) (connector.AuthCompleteResult, error)
	Logout(ctx context.Context, userSegment string, cfg connector.ConfigState) error
	ListResources(ctx context.Context, userSegment string, cfg connector.ConfigState, q connector.ResourceQuery) (connector.ResourceListResult, error)
	ReadResource(ctx context.Context, userSegment string, cfg connector.ConfigState, id, kind string) (connector.ResourceContent, error)
	PreparePublish(ctx context.Context, cfg connector.ConfigState, in connector.PublishPrepInput) (connector.PublishPrepPlan, error)
}

// OAuthCallbackDriver is implemented by connectors supporting web/QR OAuth 2.0 callbacks
// so end-users can scan a QR code on mobile without creating individual developer apps.
type OAuthCallbackDriver interface {
	HandleOAuthCallback(ctx context.Context, cfg connector.ConfigState, authCode, state string) (connector.OAuthCallbackResult, error)
}

// Registry resolves registered connector drivers in display order.
type Registry interface {
	List() []Driver
	Get(code string) (Driver, bool)
}

// StateStore persists administrator enable/disable flags and binary overrides per connector.
type StateStore interface {
	Get(code string) (connector.ConfigState, bool)
	Upsert(state connector.ConfigState) error
}

// AuditWriter records administrative connector actions.
type AuditWriter interface {
	WriteAuditLog(ctx context.Context, entry iam.AuditLogEntry) error
}

// IDGenerator produces opaque audit record identifiers.
type IDGenerator interface {
	NewToken() (string, error)
}
