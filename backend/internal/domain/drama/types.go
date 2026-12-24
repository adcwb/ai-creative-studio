package drama

import "time"

type AssetKind string

const (
	AssetCharacter AssetKind = "character"
	AssetScene     AssetKind = "scene"
	AssetProp      AssetKind = "prop"
)

type Series struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspace_id"`
	OwnerUserID  string    `json:"owner_user_id"`
	DeptID       string    `json:"dept_id"`
	Title        string    `json:"title"`
	WorldSetting string    `json:"world_setting"`
	StyleGuide   string    `json:"style_guide"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type BibleAsset struct {
	ID           string    `json:"id"`
	SeriesID     string    `json:"series_id"`
	Kind         AssetKind `json:"kind"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	LockedVer    int       `json:"locked_version"`
	RefImageURLs []string  `json:"ref_image_urls"`
	VoiceID      string    `json:"voice_id,omitempty"`
	StyleTokens  []string  `json:"style_tokens"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ScriptParagraph struct {
	ID      string `json:"id"`
	Index   int    `json:"index"`
	Speaker string `json:"speaker,omitempty"`
	Text    string `json:"text"`
}

type Episode struct {
	ID            string            `json:"id"`
	SeriesID      string            `json:"series_id"`
	EpisodeNumber int               `json:"episode_number"`
	Title         string            `json:"title"`
	ScriptText    string            `json:"script_text"`
	Paragraphs    []ScriptParagraph `json:"paragraphs_json"`
	StateSummary  string            `json:"state_summary,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// TenElements stores the 10 standard film/animation storyboard director controls.
type TenElements struct {
	ShotSize          string  `json:"shot_size"`
	CameraAngle       string  `json:"camera_angle"`
	CameraMovement    string  `json:"camera_movement"`
	SubjectAction     string  `json:"subject_action"`
	StaticComposition string  `json:"static_composition,omitempty"`
	MotionDirective   string  `json:"motion_directive,omitempty"`
	Dialogue          string  `json:"dialogue"`
	Lighting          string  `json:"lighting"`
	Atmosphere        string  `json:"atmosphere"`
	SoundFX           string  `json:"sound_fx"`
	DurationSec       float64 `json:"duration_sec"`
	AspectRatio       string  `json:"aspect_ratio"`
}

type AssetPinRef struct {
	AssetID       string    `json:"asset_id"`
	AssetKind     AssetKind `json:"asset_kind"`
	PinnedVersion int       `json:"pinned_version"`
	VoiceID       string    `json:"voice_id,omitempty"`
}

type ShotCandidate struct {
	ID           string    `json:"id"`
	TaskID       string    `json:"task_id"`
	SlotCode     string    `json:"slot_code"`
	Kind         string    `json:"kind,omitempty"`   // image | video
	Status       string    `json:"status,omitempty"` // queued | running | succeeded | failed
	ErrorMessage string    `json:"error_message,omitempty"`
	ModelCode    string    `json:"model_code,omitempty"`
	MediaURL     string    `json:"media_url"`
	LastFrameURL string    `json:"last_frame_url,omitempty"`
	DurationMS   int       `json:"duration_ms,omitempty"`
	Seed         int64     `json:"seed,omitempty"`
	Selected     bool      `json:"selected"`
	CreatedAt    time.Time `json:"created_at,omitempty"`
}

type GenerationRun struct {
	ID              string     `json:"id"`
	WorkspaceID     string     `json:"workspace_id"`
	SeriesID        string     `json:"series_id"`
	EpisodeID       string     `json:"episode_id,omitempty"`
	Kind            string     `json:"kind"`   // script | storyboard
	Status          string     `json:"status"` // running | succeeded | failed
	PromptSummary   string     `json:"prompt_summary,omitempty"`
	ModelCode       string     `json:"model_code,omitempty"`
	ResultEpisodeID string     `json:"result_episode_id,omitempty"`
	ShotCount       int        `json:"shot_count,omitempty"`
	ErrorMessage    string     `json:"error_message,omitempty"`
	CreatedBy       string     `json:"created_by,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
}

type Shot struct {
	ID                  string          `json:"id"`
	EpisodeID           string          `json:"episode_id"`
	SequenceNo          int             `json:"sequence_no"`
	SourceParagraphID   string          `json:"source_paragraph_id"`
	Title               string          `json:"title"`
	TenElements         TenElements     `json:"ten_elements_json"`
	PinnedAssets        []AssetPinRef   `json:"pinned_assets_json"`
	Candidates          []ShotCandidate `json:"candidates_json"`
	SelectedCandidateID string          `json:"selected_candidate_id"`
	Status              string          `json:"status"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
}

type ContinuityConflict struct {
	ShotID    string `json:"shot_id"`
	ShotTitle string `json:"shot_title"`
	AssetID   string `json:"asset_id,omitempty"`
	Code      string `json:"code"`
	Message   string `json:"message"`
}

type PushTimelineClip struct {
	ShotID        string `json:"shot_id"`
	Title         string `json:"title"`
	MediaURL      string `json:"media_url"`
	HasVideo      bool   `json:"-"`
	DurationMS    int    `json:"duration_ms"`
	Dialogue      string `json:"dialogue,omitempty"`
	VoiceID       string `json:"voice_id,omitempty"`
	AspectRatio   string `json:"aspect_ratio"`
	SequenceNo    int    `json:"sequence_no"`
	VoiceAudioURL string `json:"voice_audio_url,omitempty"`
}
