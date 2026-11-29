package avatarapp

import (
	"context"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/avatar"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type CreateProfileInput struct {
	WorkspaceID      string            `json:"workspace_id"`
	Name             string            `json:"name"`
	PortraitImageURL string            `json:"portrait_image_url,omitempty"`
	BaseVideoURL     string            `json:"base_video_url,omitempty"`
	VoiceID          string            `json:"voice_id"`
	PreferredEngine  avatar.EngineMode `json:"preferred_engine,omitempty"`
}

type CreateScienceJobInput struct {
	WorkspaceID     string            `json:"workspace_id"`
	AvatarProfileID string            `json:"avatar_profile_id"`
	EngineMode      avatar.EngineMode `json:"engine_mode,omitempty"`
	ScriptText      string            `json:"script_text"`
	Resolution      string            `json:"resolution,omitempty"`
	FPS             int               `json:"fps,omitempty"`
}

type StartLiveSessionInput struct {
	WorkspaceID     string            `json:"workspace_id"`
	AvatarProfileID string            `json:"avatar_profile_id"`
	Title           string            `json:"title"`
	OutputMode      avatar.OutputMode `json:"output_mode,omitempty"`
	RTMPTargetURL   string            `json:"rtmp_target_url,omitempty"`
	ScriptQueue     []string          `json:"script_queue,omitempty"`
}

type EnqueueDanmakuInput struct {
	Author   string `json:"author"`
	Content  string `json:"content"`
	Priority int    `json:"priority"`
}

type SwitchLiveStateInput struct {
	State avatar.LiveState `json:"state"`
}

type TaskDispatchRequest struct {
	IdempotencyKey string
	WorkspaceID    string
	SlotCode       string
	Prompt         string
	Extra          map[string]any
}

type TaskDispatcher interface {
	DispatchTask(ctx context.Context, actor iam.SubjectContext, req TaskDispatchRequest) (string, error)
}

type IDGenerator interface {
	NewToken() (string, error)
}

type Store interface {
	ListProfiles(ctx context.Context, workspaceID string) ([]avatar.AvatarProfile, error)
	GetProfile(ctx context.Context, id string) (*avatar.AvatarProfile, error)
	CreateProfile(ctx context.Context, p avatar.AvatarProfile) (*avatar.AvatarProfile, error)

	ListJobs(ctx context.Context, workspaceID string) ([]avatar.AvatarJob, error)
	CreateJob(ctx context.Context, j avatar.AvatarJob) (*avatar.AvatarJob, error)

	ListLiveSessions(ctx context.Context, workspaceID string) ([]avatar.LiveSession, error)
	GetLiveSession(ctx context.Context, id string) (*avatar.LiveSession, error)
	CreateLiveSession(ctx context.Context, s avatar.LiveSession) (*avatar.LiveSession, error)
	UpdateLiveSession(ctx context.Context, s avatar.LiveSession) (*avatar.LiveSession, error)
}
