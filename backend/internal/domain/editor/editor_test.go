package editor

import "testing"

func TestValidateProjectDurationAndDuckingWindows(t *testing.T) {
	proj := Project{
		Title: "多轨有声测试片",
		Tracks: []TimelineTrack{
			{
				ID:   "tr_video",
				Kind: TrackVideo,
				Name: "主视频轨",
				Clips: []TimelineClip{
					{ID: "v1", Label: "镜头1", MediaURL: "s3://studio/v1.mp4", StartMS: 0, DurationMS: 3000, TrimInMS: 0, TrimOutMS: 3000, Volume: 1},
					{
						ID:         "v2",
						Label:      "镜头2",
						MediaURL:   "s3://studio/v2.mp4",
						StartMS:    2500, // 500ms cross-dissolve overlap
						DurationMS: 3000,
						TrimInMS:   0,
						TrimOutMS:  3000,
						Volume:     1,
						Transition: &TransitionSpec{Kind: "cross_dissolve", DurationMS: 500},
					},
				},
			},
			{
				ID:   "tr_voice",
				Kind: TrackVoice,
				Name: "配音轨",
				Clips: []TimelineClip{
					{ID: "a1", Label: "旁白1", MediaURL: "s3://studio/a1.wav", StartMS: 1000, DurationMS: 2000, Volume: 1},
				},
			},
		},
		Ducking: DefaultDucking(),
	}

	if err := ValidateProject(&proj); err != nil {
		t.Fatalf("expected valid project, got %v", err)
	}
	if dur := ComputeTotalDurationMS(proj); dur != 5500 {
		t.Fatalf("expected overlapped duration 5500ms, got %d", dur)
	}
	windows := ComputeBgmDuckingWindows(proj)
	if len(windows) != 1 || windows[0].StartMS != 880 || windows[0].EndMS != 3280 {
		t.Fatalf("unexpected ducking windows: %+v", windows)
	}
}
