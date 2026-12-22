package editorapp

import (
	"context"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type CreateProjectInput struct {
	WorkspaceID   string                 `json:"workspace_id"`
	Title         string                 `json:"title"`
	FPS           int                    `json:"fps,omitempty"`
	Width         int                    `json:"width,omitempty"`
	Height        int                    `json:"height,omitempty"`
	Tracks        []editor.TimelineTrack `json:"tracks_json,omitempty"`
	Ducking       *editor.DuckingConfig  `json:"ducking_json,omitempty"`
	SubtitleStyle *editor.SubtitleStyle  `json:"subtitle_style,omitempty"`
}

type UpdateProjectInput struct {
	Title         *string                `json:"title,omitempty"`
	FPS           *int                   `json:"fps,omitempty"`
	Width         *int                   `json:"width,omitempty"`
	Height        *int                   `json:"height,omitempty"`
	Tracks        []editor.TimelineTrack `json:"tracks_json"`
	Ducking       *editor.DuckingConfig  `json:"ducking_json,omitempty"`
	SubtitleStyle *editor.SubtitleStyle  `json:"subtitle_style,omitempty"`
}

type DramaClipImport struct {
	HasVideo      bool
	ShotID        string `json:"shot_id"`
	Title         string `json:"title"`
	MediaURL      string `json:"media_url"`
	DurationMS    int    `json:"duration_ms"`
	Dialogue      string `json:"dialogue,omitempty"`
	VoiceID       string `json:"voice_id,omitempty"`
	VoiceAudioURL string `json:"voice_audio_url,omitempty"`
	AspectRatio   string `json:"aspect_ratio,omitempty"`
}

type RenderDispatchRequest struct {
	IdempotencyKey string
	WorkspaceID    string
	ProjectID      string
	Title          string
	TotalMS        int
	Extra          map[string]any
}

type RenderDispatcher interface {
	DispatchRenderTask(ctx context.Context, actor iam.SubjectContext, req RenderDispatchRequest) (string, error)
}

type WorkspaceAccessChecker interface {
	CanAccessWorkspace(ctx context.Context, actor iam.SubjectContext, workspaceID string) (bool, error)
}

type DraftExporter interface {
	BuildZip(ctx context.Context, project editor.Project) ([]byte, error)
}

type IDGenerator interface {
	NewToken() (string, error)
}

type Store interface {
	ListProjects(ctx context.Context, workspaceID string) ([]editor.Project, error)
	GetProject(ctx context.Context, projectID string) (*editor.Project, error)
	CreateProject(ctx context.Context, p editor.Project) (*editor.Project, error)
	UpdateProject(ctx context.Context, p editor.Project) (*editor.Project, error)
	DeleteProject(ctx context.Context, projectID string) error
}
