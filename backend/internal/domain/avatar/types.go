package avatar

import "time"

type EngineMode string

const (
	EngineMuseTalk15   EngineMode = "musetalk_1_5"
	EngineEchoMimicV2  EngineMode = "echomimic_v2"
	EngineFlashHeadRTC EngineMode = "flashhead_rtc"
)

type OutputMode string

const (
	OutputOBSClean OutputMode = "obs_clean"
	OutputRTMPPush OutputMode = "rtmp_push"
)

type LiveState string

const (
	LiveIdle             LiveState = "idle"
	LiveScriptCruise     LiveState = "script_cruise"
	LiveDanmakuInterject LiveState = "danmaku_interject"
	LiveHumanTakeover    LiveState = "human_takeover"
	LiveStopped          LiveState = "stopped"
)

type AvatarProfile struct {
	ID                  string     `json:"id"`
	WorkspaceID         string     `json:"workspace_id"`
	OwnerUserID         string     `json:"owner_user_id"`
	Name                string     `json:"name"`
	PortraitImageURL    string     `json:"portrait_image_url,omitempty"`
	BaseVideoURL        string     `json:"base_video_url,omitempty"`
	VoiceID             string     `json:"voice_id"`
	PreferredEngine     EngineMode `json:"preferred_engine"`
	AIWatermarkRequired bool       `json:"ai_watermark_required"`
	Status              string     `json:"status"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type AvatarJob struct {
	ID                 string     `json:"id"`
	WorkspaceID        string     `json:"workspace_id"`
	OwnerUserID        string     `json:"owner_user_id"`
	AvatarProfileID    string     `json:"avatar_profile_id"`
	EngineMode         EngineMode `json:"engine_mode"`
	ScriptText         string     `json:"script_text"`
	Resolution         string     `json:"resolution"`
	FPS                int        `json:"fps"`
	AIWatermarkApplied bool       `json:"ai_watermark_applied"`
	TaskID             string     `json:"task_id"`
	OutputURL          string     `json:"output_url,omitempty"`
	Status             string     `json:"status"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type DanmakuItem struct {
	ID       string `json:"id"`
	Author   string `json:"author"`
	Content  string `json:"content"`
	Priority int    `json:"priority"` // higher = earlier interjection
}

type LiveSession struct {
	ID                  string        `json:"id"`
	WorkspaceID         string        `json:"workspace_id"`
	OwnerUserID         string        `json:"owner_user_id"`
	AvatarProfileID     string        `json:"avatar_profile_id"`
	Title               string        `json:"title"`
	OutputMode          OutputMode    `json:"output_mode"`
	RTMPTargetURL       string        `json:"rtmp_target_url,omitempty"`
	State               LiveState     `json:"state"`
	ScriptQueue         []string      `json:"script_queue"`
	DanmakuQueue        []DanmakuItem `json:"danmaku_queue"`
	HumanTakeoverActive bool          `json:"human_takeover_active"`
	AIWatermarkApplied  bool          `json:"ai_watermark_applied"`
	CreatedAt           time.Time     `json:"created_at"`
	UpdatedAt           time.Time     `json:"updated_at"`
}

type WebRTCSignalRequest struct {
	AvatarProfileID string `json:"avatar_profile_id"`
	SDPOffer        string `json:"sdp_offer"`
	BargeInEnabled  bool   `json:"barge_in_enabled"`
}

type WebRTCSignalResponse struct {
	SessionID          string `json:"session_id"`
	Engine             string `json:"engine"`
	VAD                string `json:"vad"`
	SDPAnswer          string `json:"sdp_answer"`
	BargeInEnabled     bool   `json:"barge_in_enabled"`
	AIWatermarkApplied bool   `json:"ai_watermark_applied"`
}
