package editor

import "time"

type TrackKind string

const (
	TrackVideo    TrackKind = "video"
	TrackOverlay  TrackKind = "overlay"
	TrackVoice    TrackKind = "voice"
	TrackBGM      TrackKind = "bgm"
	TrackSFX      TrackKind = "sfx"
	TrackSubtitle TrackKind = "subtitle"
)

type SubtitleStyle struct {
	FontName     string `json:"font_name,omitempty"`
	FontSize     int    `json:"font_size,omitempty"`
	PrimaryColor string `json:"primary_color,omitempty"` // #RRGGBB
	OutlineColor string `json:"outline_color,omitempty"` // #RRGGBB
	Alignment    int    `json:"alignment,omitempty"`     // ASS 1..9 (default 2 = bottom center)
	MarginV      int    `json:"margin_v,omitempty"`
}

type TransitionSpec struct {
	Kind       string `json:"kind"` // none | cross_dissolve | fade_black | wipe
	DurationMS int    `json:"duration_ms"`
}

type KeyframeSpec struct {
	TimeMS   int     `json:"time_ms"`
	Property string  `json:"property"` // opacity | scale | x | y | volume
	Value    float64 `json:"value"`
}

type DuckingConfig struct {
	Enabled   bool    `json:"enabled"`
	TargetDB  float64 `json:"target_db"`
	AttackMS  int     `json:"attack_ms"`
	ReleaseMS int     `json:"release_ms"`
}

type TimelineClip struct {
	ID         string          `json:"id"`
	Label      string          `json:"label"`
	MediaURL   string          `json:"media_url,omitempty"`
	StartMS    int             `json:"start_ms"`
	DurationMS int             `json:"duration_ms"`
	TrimInMS   int             `json:"trim_in_ms"`
	TrimOutMS  int             `json:"trim_out_ms"`
	Volume     float64         `json:"volume"`
	Speed      float64         `json:"speed,omitempty"`
	Text       string          `json:"text,omitempty"`
	VoiceID    string          `json:"voice_id,omitempty"`
	Transition *TransitionSpec `json:"transition,omitempty"`
	Keyframes  []KeyframeSpec  `json:"keyframes,omitempty"`
}

type TimelineTrack struct {
	ID    string         `json:"id"`
	Kind  TrackKind      `json:"kind"`
	Name  string         `json:"name"`
	Muted bool           `json:"muted"`
	Clips []TimelineClip `json:"clips"`
}

type Project struct {
	ID               string          `json:"id"`
	WorkspaceID      string          `json:"workspace_id"`
	OwnerUserID      string          `json:"owner_user_id"`
	DeptID           string          `json:"dept_id"`
	Title            string          `json:"title"`
	FPS              int             `json:"fps"`
	Width            int             `json:"width"`
	Height           int             `json:"height"`
	Tracks           []TimelineTrack `json:"tracks_json"`
	Ducking          DuckingConfig   `json:"ducking_json"`
	SubtitleStyle    *SubtitleStyle  `json:"subtitle_style,omitempty"`
	LastRenderTaskID string          `json:"last_render_task_id,omitempty"`
	LastRenderURL    string          `json:"last_render_url,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

type DuckingWindow struct {
	StartMS  int     `json:"start_ms"`
	EndMS    int     `json:"end_ms"`
	TargetDB float64 `json:"target_db"`
}
