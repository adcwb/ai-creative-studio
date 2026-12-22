package audioapp

import (
	"context"
	"io"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

// BlobReader streams synthesized dubbing line audio files for master bundle export.
type BlobReader interface {
	GetStream(ctx context.Context, key string) (io.ReadCloser, error)
}

// DubbingDeleteStore is an optional extension on Store supporting dubbing project deletion.
type DubbingDeleteStore interface {
	DeleteDubbingProject(ctx context.Context, id string) error
}

type CloneVoiceInput struct {
	WorkspaceID          string   `json:"workspace_id"`
	Scope                string   `json:"scope,omitempty"`
	Name                 string   `json:"name"`
	Language             string   `json:"language,omitempty"`
	Engine               string   `json:"engine,omitempty"`
	ReferenceAudioURL    string   `json:"reference_audio_url"`
	ReferenceDurationSec float64  `json:"reference_duration_sec"`
	ReferenceTranscript  string   `json:"reference_transcript,omitempty"`
	Tags                 []string `json:"tags,omitempty"`
}

type CreateDubbingProjectInput struct {
	WorkspaceID string              `json:"workspace_id"`
	Title       string              `json:"title"`
	Lines       []audio.DubbingLine `json:"lines_json,omitempty"`
}

type UpdateDubbingProjectInput struct {
	Title *string             `json:"title,omitempty"`
	Lines []audio.DubbingLine `json:"lines_json"`
}

type CreateTranscriptInput struct {
	WorkspaceID        string   `json:"workspace_id"`
	Title              string   `json:"title"`
	SourceMediaURL     string   `json:"source_media_url"`
	Language           string   `json:"language,omitempty"`
	Hotwords           []string `json:"hotwords,omitempty"`
	DiarizationEnabled bool     `json:"diarization_enabled"`
}

type GenerateSoundFXInput struct {
	WorkspaceID string  `json:"workspace_id"`
	Kind        string  `json:"kind"`
	Style       string  `json:"style,omitempty"`
	Prompt      string  `json:"prompt"`
	DurationSec float64 `json:"duration_sec"`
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

type Store interface {
	ListVoices(ctx context.Context, workspaceID, deptID string) ([]audio.VoiceProfile, error)
	GetVoice(ctx context.Context, id string) (*audio.VoiceProfile, error)
	CreateVoice(ctx context.Context, v audio.VoiceProfile) (*audio.VoiceProfile, error)
	DeleteVoice(ctx context.Context, id string) error

	ListDubbingProjects(ctx context.Context, workspaceID string) ([]audio.DubbingProject, error)
	GetDubbingProject(ctx context.Context, id string) (*audio.DubbingProject, error)
	CreateDubbingProject(ctx context.Context, p audio.DubbingProject) (*audio.DubbingProject, error)
	UpdateDubbingProject(ctx context.Context, p audio.DubbingProject) (*audio.DubbingProject, error)

	ListTranscripts(ctx context.Context, workspaceID string) ([]audio.Transcript, error)
	GetTranscript(ctx context.Context, id string) (*audio.Transcript, error)
	CreateTranscript(ctx context.Context, tr audio.Transcript) (*audio.Transcript, error)
	UpdateTranscriptSegments(ctx context.Context, id string, segs []audio.TranscriptSegment) (*audio.Transcript, error)
}

type IDGenerator interface {
	NewToken() (string, error)
}
