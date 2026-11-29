package jianying

import (
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
)

func TestBuildAndValidateDraftZip(t *testing.T) {
	proj := editor.Project{
		ID:     "ed_1",
		Title:  "产品科普片草稿",
		FPS:    25,
		Width:  1920,
		Height: 1080,
		Tracks: []editor.TimelineTrack{
			{
				ID:   "tr_v",
				Kind: editor.TrackVideo,
				Name: "视频轨",
				Clips: []editor.TimelineClip{
					{ID: "clip_1", Label: "开场镜头", MediaURL: `C:\secret\private\raw.mp4`, StartMS: 0, DurationMS: 3000, TrimInMS: 0, TrimOutMS: 3000, Volume: 1},
				},
			},
			{
				ID:   "tr_a",
				Kind: editor.TrackVoice,
				Name: "配音轨",
				Clips: []editor.TimelineClip{
					{ID: "vo_1", Label: "旁白", MediaURL: "/home/dev/voice.wav", StartMS: 0, DurationMS: 2500, TrimInMS: 0, TrimOutMS: 2500, Volume: 1},
				},
			},
			{
				ID:   "tr_sub",
				Kind: editor.TrackSubtitle,
				Name: "字幕轨",
				Clips: []editor.TimelineClip{
					{ID: "sub_1", Label: "字幕1", StartMS: 0, DurationMS: 2500, TrimInMS: 0, TrimOutMS: 2500, Text: "欢迎体验映创私有工作台"},
				},
			},
		},
		Ducking: editor.DefaultDucking(),
	}

	rawZip, err := NewBuilder().BuildZip(proj)
	if err != nil {
		t.Fatalf("BuildZip failed: %v", err)
	}
	if err := ValidateDraftZip(rawZip, proj); err != nil {
		t.Fatalf("ValidateDraftZip failed: %v", err)
	}
}
