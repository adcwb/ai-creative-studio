package dramaapp

import (
	"context"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/drama"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type CreateSeriesInput struct {
	WorkspaceID  string `json:"workspace_id"`
	Title        string `json:"title"`
	WorldSetting string `json:"world_setting,omitempty"`
	StyleGuide   string `json:"style_guide,omitempty"`
}

type UpdateSeriesInput struct {
	Title        *string `json:"title,omitempty"`
	WorldSetting *string `json:"world_setting,omitempty"`
	StyleGuide   *string `json:"style_guide,omitempty"`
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

type UpdateEpisodeInput struct {
	Title         *string `json:"title,omitempty"`
	ScriptText    *string `json:"script_text,omitempty"`
	EpisodeNumber *int    `json:"episode_number,omitempty"`
}

type ReorderShotsInput struct {
	ShotIDs []string `json:"shot_ids"`
}

type BatchGenerateInput struct {
	Kind     string `json:"kind"`
	SlotCode string `json:"slot_code,omitempty"`
}

type BatchGenerateResult struct {
	Submitted int      `json:"submitted"`
	Skipped   int      `json:"skipped"`
	TaskIDs   []string `json:"task_ids"`
	Failed    []string `json:"failed"`
}

type EpisodeUpdateStore interface {
	UpdateEpisode(ctx context.Context, ep drama.Episode) (*drama.Episode, error)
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
	DurationSeconds     int
	ReferenceImageCount int
	Extra               map[string]any
}

type TaskDispatcher interface {
	DispatchTask(ctx context.Context, actor iam.SubjectContext, req TaskDispatchRequest) (string, error)
}

type ShotCandidateStore interface {
	AppendShotCandidate(context.Context, string, string, drama.ShotCandidate) (*drama.Shot, error)
	UpdateShotCandidates(context.Context, drama.Shot, time.Time) (*drama.Shot, error)
}

type EditorPusher interface {
	ImportDramaEpisode(ctx context.Context, actor iam.SubjectContext, workspaceID, title string, clips []drama.PushTimelineClip) (string, error)
}

type EditorMediaUpdater interface {
	ApplyDramaMedia(context.Context, iam.SubjectContext, string, string, []drama.PushTimelineClip) error
}

type EditorSource struct {
	SeriesID  string `json:"series_id"`
	EpisodeID string `json:"episode_id"`
}

type EditorSourceReader interface {
	FindEditorSource(context.Context, string, []string) (*EditorSource, error)
}

type WorkspaceAccessChecker interface {
	CanAccessWorkspace(ctx context.Context, actor iam.SubjectContext, workspaceID string) (bool, error)
}

type TaskStatusSnapshot struct {
	TaskID       string
	Status       string
	MediaURL     string
	LastFrameURL string
	DurationMS   int
	ModelCode    string
	ErrorMessage string
}

type TaskStatusReader interface {
	GetTaskStatus(ctx context.Context, actor iam.SubjectContext, workspaceID, taskID string) (*TaskStatusSnapshot, error)
}

type IDGenerator interface {
	NewToken() (string, error)
}

type Store interface {
	ListSeries(ctx context.Context, workspaceID string) ([]drama.Series, error)
	GetSeries(ctx context.Context, seriesID string) (*drama.Series, error)
	CreateSeries(ctx context.Context, s drama.Series) (*drama.Series, error)
	UpdateSeries(ctx context.Context, s drama.Series) (*drama.Series, error)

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

type DeleteStore interface {
	DeleteSeries(ctx context.Context, seriesID string) error
	DeleteAsset(ctx context.Context, seriesID, assetID string) error
	DeleteEpisode(ctx context.Context, episodeID string) error
	DeleteShot(ctx context.Context, episodeID, shotID string) error
}

type GenerationRunStore interface {
	CreateGenerationRun(ctx context.Context, run drama.GenerationRun) (*drama.GenerationRun, error)
	UpdateGenerationRun(ctx context.Context, run drama.GenerationRun) error
	ListGenerationRuns(ctx context.Context, seriesID string, limit int) ([]drama.GenerationRun, error)
}

type GeneratedAssetSpec struct {
	Kind        drama.AssetKind `json:"kind"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	VoiceID     string          `json:"voice_id,omitempty"`
}

type BibleDraftInput struct {
	EpisodeID string `json:"episode_id,omitempty"`
	SceneIdea string `json:"scene_idea,omitempty"`
}

type BibleDraftRequest struct {
	SeriesTitle  string               `json:"series_title"`
	WorldSetting string               `json:"world_setting"`
	StyleGuide   string               `json:"style_guide"`
	Script       string               `json:"script"`
	SceneIdea    string               `json:"scene_idea"`
	Assets       []GeneratedAssetSpec `json:"existing_assets"`
}

type BibleDraft struct {
	WorldSetting string               `json:"world_setting"`
	StyleGuide   string               `json:"style_guide"`
	Assets       []GeneratedAssetSpec `json:"assets"`
}

type BibleDraftGenerator interface {
	GenerateBibleDraft(context.Context, iam.SubjectContext, string, BibleDraftRequest) (*BibleDraft, error)
}

type GeneratedShotSpec struct {
	ParagraphIndex int               `json:"paragraph_index"`
	Title          string            `json:"title"`
	TenElements    drama.TenElements `json:"ten_elements"`
}

type PreviousEpisodeSummary struct {
	EpisodeNumber    int    `json:"episode_number"`
	Title            string `json:"title"`
	ScriptSummary    string `json:"script_summary"`
	EndingShotTitle  string `json:"ending_shot_title,omitempty"`
	EndingShotAction string `json:"ending_shot_action,omitempty"`
	EndingDialogue   string `json:"ending_dialogue,omitempty"`
	StateSummary     string `json:"state_summary,omitempty"`
}

type GenerateScriptRequest struct {
	SeriesTitle      string                   `json:"series_title"`
	WorldSetting     string                   `json:"world_setting"`
	StyleGuide       string                   `json:"style_guide"`
	SceneIdea        string                   `json:"scene_idea"`
	Genre            string                   `json:"genre"`
	TargetShots      int                      `json:"target_shots"`
	ExistingAssets   []GeneratedAssetSpec     `json:"existing_assets,omitempty"`
	PreviousEpisodes []PreviousEpisodeSummary `json:"previous_episodes,omitempty"`
}

type GeneratedScriptResult struct {
	EpisodeTitle        string               `json:"episode_title"`
	ScriptText          string               `json:"script_text"`
	EpisodeStateSummary string               `json:"episode_state_summary,omitempty"`
	Assets              []GeneratedAssetSpec `json:"assets"`
	Shots               []GeneratedShotSpec  `json:"shots"`
	EngineSource        string               `json:"engine_source"`
}

type GenerateStoryboardRequest struct {
	SeriesTitle string                  `json:"series_title"`
	Episode     drama.Episode           `json:"episode"`
	Assets      []drama.BibleAsset      `json:"assets"`
	Paragraphs  []drama.ScriptParagraph `json:"paragraphs"`
	TargetShots int                     `json:"target_shots"`
}

type GenerateStoryboardResult struct {
	Shots        []GeneratedShotSpec `json:"shots"`
	EngineSource string              `json:"engine_source"`
}

type ScriptGenerator interface {
	GenerateScript(ctx context.Context, req GenerateScriptRequest) (*GeneratedScriptResult, error)
	GenerateStoryboard(ctx context.Context, req GenerateStoryboardRequest) (*GenerateStoryboardResult, error)
}

type GenerateFromSceneInput struct {
	EpisodeNumber  int    `json:"episode_number,omitempty"`
	EpisodeTitle   string `json:"episode_title,omitempty"`
	SceneIdea      string `json:"scene_idea"`
	Genre          string `json:"genre,omitempty"`
	TargetShots    int    `json:"target_shots,omitempty"`
	AutoStoryboard bool   `json:"auto_storyboard"`
}

type GenerateFromSceneResult struct {
	Episode      drama.Episode      `json:"episode"`
	Assets       []drama.BibleAsset `json:"assets"`
	Shots        []drama.Shot       `json:"shots"`
	EngineSource string             `json:"engine_source"`
}

type GenerateStoryboardResultPayload struct {
	EpisodeID    string       `json:"episode_id"`
	Shots        []drama.Shot `json:"shots"`
	EngineSource string       `json:"engine_source"`
}

type RepairContinuityInput struct {
	ShotID  string `json:"shot_id,omitempty"`
	AssetID string `json:"asset_id,omitempty"`
}

type RepairContinuityResult struct {
	FixedCount         int                        `json:"fixed_count"`
	Shots              []drama.Shot               `json:"shots"`
	RemainingConflicts []drama.ContinuityConflict `json:"remaining_conflicts"`
}
