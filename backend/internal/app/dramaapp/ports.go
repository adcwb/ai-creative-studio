package dramaapp

import (
	"context"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/drama"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type CreateSeriesInput struct {
	WorkspaceID  string `json:"workspace_id"`
	Title        string `json:"title"`
	WorldSetting string `json:"world_setting,omitempty"`
	StyleGuide   string `json:"style_guide,omitempty"`
}

type UpsertAssetInput struct {
	ID           string          `json:"id,omitempty"`
	Kind         drama.AssetKind `json:"kind"`
	Name         string          `json:"name"`
	Description  string          `json:"description,omitempty"`
	RefImageURLs []string        `json:"ref_image_urls,omitempty"`
	VoiceID      string          `json:"voice_id,omitempty"`
	StyleTokens  []string        `json:"style_tokens,omitempty"`
}

type CreateEpisodeInput struct {
	EpisodeNumber int    `json:"episode_number"`
	Title         string `json:"title"`
	ScriptText    string `json:"script_text"`
}

type UpsertShotInput struct {
	ID                  string                `json:"id,omitempty"`
	SequenceNo          int                   `json:"sequence_no"`
	SourceParagraphID   string                `json:"source_paragraph_id,omitempty"`
	Title               string                `json:"title"`
	TenElements         drama.TenElements     `json:"ten_elements_json"`
	PinnedAssets        []drama.AssetPinRef   `json:"pinned_assets_json,omitempty"`
	Candidates          []drama.ShotCandidate `json:"candidates_json,omitempty"`
	SelectedCandidateID string                `json:"selected_candidate_id,omitempty"`
	Status              string                `json:"status,omitempty"`
}

type SeriesDetail struct {
	Series   drama.Series       `json:"series"`
	Assets   []drama.BibleAsset `json:"assets"`
	Episodes []drama.Episode    `json:"episodes"`
}

type TaskDispatchRequest struct {
	IdempotencyKey      string
	WorkspaceID         string
	SlotCode            string
	Prompt              string
	AspectRatio         string
	ReferenceImageCount int
	Extra               map[string]any
}

type TaskDispatcher interface {
	DispatchTask(ctx context.Context, actor iam.SubjectContext, req TaskDispatchRequest) (string, error)
}

type EditorPusher interface {
	ImportDramaEpisode(ctx context.Context, actor iam.SubjectContext, workspaceID, title string, clips []drama.PushTimelineClip) (string, error)
}

type IDGenerator interface {
	NewToken() (string, error)
}

type Store interface {
	ListSeries(ctx context.Context, workspaceID string) ([]drama.Series, error)
	GetSeries(ctx context.Context, seriesID string) (*drama.Series, error)
	CreateSeries(ctx context.Context, s drama.Series) (*drama.Series, error)

	ListAssets(ctx context.Context, seriesID string) ([]drama.BibleAsset, error)
	GetAsset(ctx context.Context, seriesID, assetID string) (*drama.BibleAsset, error)
	UpsertAsset(ctx context.Context, a drama.BibleAsset) (*drama.BibleAsset, error)

	ListEpisodes(ctx context.Context, seriesID string) ([]drama.Episode, error)
	GetEpisode(ctx context.Context, episodeID string) (*drama.Episode, error)
	CreateEpisode(ctx context.Context, ep drama.Episode) (*drama.Episode, error)

	ListShots(ctx context.Context, episodeID string) ([]drama.Shot, error)
	GetShot(ctx context.Context, episodeID, shotID string) (*drama.Shot, error)
	UpsertShot(ctx context.Context, sh drama.Shot) (*drama.Shot, error)
}
