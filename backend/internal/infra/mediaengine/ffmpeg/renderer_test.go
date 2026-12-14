package ffmpeg

import (
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
)

func TestBuildRenderPlanAndProbeValidation(t *testing.T) {
	proj := editor.Project{
		ID:     "ed_1",
		Title:  "科普测试成片",
		FPS:    25,
		Width:  1920,
		Height: 1080,
		Tracks: []editor.TimelineTrack{
			{
				ID:   "tr_v",
				Kind: editor.TrackVideo,
				Name: "Video",
				Clips: []editor.TimelineClip{
					{ID: "v1", Label: "Shot 1", MediaURL: "s3://studio/s1.mp4", StartMS: 0, DurationMS: 3000, TrimInMS: 0, TrimOutMS: 3000, Volume: 1},
					{ID: "v2", Label: "Shot 2", MediaURL: "s3://studio/s2.mp4", StartMS: 2500, DurationMS: 3000, TrimInMS: 0, TrimOutMS: 3000, Volume: 1, Transition: &editor.TransitionSpec{Kind: "cross_dissolve", DurationMS: 500}},
				},
			},
			{
				ID:   "tr_vo",
				Kind: editor.TrackVoice,
				Name: "Voice",
				Clips: []editor.TimelineClip{
					{ID: "vo1", Label: "Narrator", MediaURL: "s3://studio/vo1.wav", StartMS: 500, DurationMS: 2000, Volume: 1},
				},
			},
			{
				ID:   "tr_bgm",
				Kind: editor.TrackBGM,
				Name: "BGM",
				Clips: []editor.TimelineClip{
					{ID: "b1", Label: "BGM", MediaURL: "s3://studio/bgm.wav", StartMS: 0, DurationMS: 5500, Volume: 0.8},
				},
			},
		},
		Ducking: editor.DefaultDucking(),
	}

	plan, err := BuildRenderPlan(proj, "/tmp/out.mp4")
	if err != nil {
		t.Fatalf("BuildRenderPlan failed: %v", err)
	}
	if plan.ExpectedDurationMS != 5500 || !strings.Contains(plan.FilterComplex, "sidechaincompress") {
		t.Fatalf("unexpected render plan: %+v", plan)
	}

	okProbe := ProbeSummary{VideoCodec: "h264", AudioCodec: "aac", Width: 1920, Height: 1080, DurationMS: 5450}
	if err := ValidateProbeSummary(okProbe, proj); err != nil {
		t.Fatalf("expected valid probe, got %v", err)
	}
	badProbe := ProbeSummary{VideoCodec: "h264", AudioCodec: "aac", Width: 1920, Height: 1080, DurationMS: 4000}
	if err := ValidateProbeSummary(badProbe, proj); err == nil {
		t.Fatal("expected duration mismatch to fail")
	}

	// Video-only still-image timeline must place -f lavfi -i anullsrc BEFORE -filter_complex and -map
	imgProj := editor.Project{
		ID:     "ed_img",
		Title:  "静态图渲染",
		FPS:    25,
		Width:  1080,
		Height: 1920,
		Tracks: []editor.TimelineTrack{
			{
				ID:   "tr_v",
				Kind: editor.TrackVideo,
				Name: "Video",
				Clips: []editor.TimelineClip{
					{ID: "img1", Label: "海报", MediaURL: "/tmp/poster.png", StartMS: 0, DurationMS: 3000, TrimInMS: 0, TrimOutMS: 3000, Volume: 1},
				},
			},
		},
	}
	imgPlan, err := BuildRenderPlan(imgProj, "/tmp/img_out.mp4")
	if err != nil {
		t.Fatalf("BuildRenderPlan for still image failed: %v", err)
	}
	joined := strings.Join(imgPlan.Args, " ")
	if !strings.Contains(joined, "-loop 1 -t 3.000 -i /tmp/poster.png") {
		t.Fatalf("expected -loop 1 for still image, got %s", joined)
	}
	anullPos := strings.Index(joined, "anullsrc")
	filterPos := strings.Index(joined, "-filter_complex")
	if anullPos < 0 || filterPos < 0 || anullPos > filterPos {
		t.Fatalf("expected anullsrc input before -filter_complex, got %s", joined)
	}
	if !strings.Contains(joined, "-map [vout] -map 1:a") {
		t.Fatalf("expected explicit null audio mapping, got %s", joined)
	}
}
