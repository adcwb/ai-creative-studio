package ffmpeg

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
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
					{ID: "vo1", Label: "Narrator", MediaURL: "s3://studio/vo1.wav", StartMS: 500, DurationMS: 2000, Volume: 1.5},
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
	if !strings.Contains(plan.FilterComplex, "volume='clip(1.500000,0,2)'") {
		t.Fatalf("expected amplified audio: %s", plan.FilterComplex)
	}
	if plan.ExpectedDurationMS != 5500 || !strings.Contains(plan.FilterComplex, "between(t,0.380,2.780)") || !strings.Contains(plan.FilterComplex, "fade=t=in:st=0:d=0.500:alpha=1") {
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
	if !strings.Contains(joined, "-loop 1 -framerate 25 -t 3.000 -i /tmp/poster.png") {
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
	if !strings.Contains(imgPlan.FilterComplex, "zoompan=") {
		t.Fatalf("expected Ken Burns zoompan filter for still image clip, got %s", imgPlan.FilterComplex)
	}

	masterPlan, err := BuildTimelineWithOptions(proj, "/tmp/master.mp4", nil, "burn", MasteringOptions{
		Deflicker: true,
		Loudnorm:  true,
	})
	if err != nil {
		t.Fatalf("BuildTimelineWithOptions failed: %v", err)
	}
	if !strings.Contains(masterPlan.FilterComplex, "deflicker=mode=pm:size=5") || !strings.Contains(masterPlan.FilterComplex, "loudnorm=I=-16:TP=-1.5:LRA=11") {
		t.Fatalf("expected mastering filters in graph, got %s", masterPlan.FilterComplex)
	}
}

func TestRenderActualTimeline(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip(bin + " unavailable")
		}
	}
	dir := t.TempDir()
	run := func(args ...string) []byte {
		cmd := exec.Command("ffmpeg", append([]string{"-loglevel", "error"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("ffmpeg failed: %s %v", out, err)
		}
		return out
	}
	run("-f", "lavfi", "-i", "color=c=red:s=640x360:d=2", "-f", "lavfi", "-i", "sine=frequency=220:duration=2", "-c:v", "libx264", "-c:a", "aac", "a.mp4")
	run("-f", "lavfi", "-i", "sine=frequency=440:duration=2", "tone.wav")
	p := editor.Project{Title: "Timeline", Width: 640, Height: 360, FPS: 25, Ducking: editor.DefaultDucking(), Tracks: []editor.TimelineTrack{
		{Kind: editor.TrackVideo, Clips: []editor.TimelineClip{{MediaURL: "a.mp4", DurationMS: 1000, Volume: 1}, {MediaURL: "a.mp4", StartMS: 1500, DurationMS: 1500, Transition: &editor.TransitionSpec{Kind: "fade_black", DurationMS: 200}, Keyframes: []editor.KeyframeSpec{{Property: "opacity", Value: 0.8}, {Property: "opacity", TimeMS: 400, Value: 1}, {Property: "scale", Value: .7}, {Property: "x", TimeMS: 300, Value: 15}}}}},
		{Kind: editor.TrackVoice, Clips: []editor.TimelineClip{{MediaURL: "tone.wav", StartMS: 500, DurationMS: 500, Volume: 1}, {MediaURL: "tone.wav", StartMS: 800, DurationMS: 400, Volume: .4}}},
		{Kind: editor.TrackSFX, Clips: []editor.TimelineClip{{MediaURL: "tone.wav", StartMS: 100, DurationMS: 500, Volume: .5}}},
		{Kind: editor.TrackBGM, Clips: []editor.TimelineClip{{MediaURL: "tone.wav", DurationMS: 2000, Volume: .2}}},
		{Kind: editor.TrackVoice, Muted: true, Clips: []editor.TimelineClip{{MediaURL: "missing.wav", DurationMS: 2000}}},
		{Kind: editor.TrackSubtitle, Clips: []editor.TimelineClip{{Text: "Studio", StartMS: 2000, DurationMS: 900}}},
	}}
	plan, err := BuildTimeline(p, "out.mp4", map[string]bool{"a.mp4": true}, "burn")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.FilterComplex, "amix=inputs=6") || strings.Contains(plan.FilterComplex, "concat=") {
		t.Fatal(plan.FilterComplex)
	}
	if err = os.WriteFile(filepath.Join(dir, "timeline.ass"), []byte(plan.Subtitles), 0600); err != nil {
		t.Fatal(err)
	}
	log := string(run(plan.Args...))
	if !strings.Contains(log, "black_start:") || !strings.Contains(log, "silence_start:") {
		t.Fatalf("missing render diagnostics: %s", log)
	}
	pcm := run("-ss", "0.540", "-i", "out.mp4", "-t", "0.25", "-vn", "-ac", "1", "-f", "s16le", "-")
	if len(pcm) < 1000 || bytes.Count(pcm, []byte{0}) > len(pcm)*9/10 {
		t.Fatal("mix is silent")
	}
	summary, err := Probe(context.Background(), filepath.Join(dir, "out.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	if err = ValidateProbeSummary(summary, p); err != nil {
		t.Fatal(err)
	}
	if summary.DurationMS < 2900 || summary.DurationMS > 3100 {
		t.Fatal(summary)
	}
	sample := func(at string) []byte {
		return run("-ss", at, "-i", "out.mp4", "-vframes", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
	}
	gap := sample("1.28")
	if len(gap) < 3 || gap[0] > 15 {
		t.Fatal("missing black gap")
	}
	frame := sample("2.32")
	white := 0
	for i := 0; i < len(frame)-2; i += 3 {
		if frame[i] > 185 && frame[i+1] > 185 && frame[i+2] > 185 {
			white++
		}
	}
	if white < 4 {
		t.Fatalf("subtitle not burned into video (white=%d)", white)
	}

	p.Tracks[0].Clips[0].Transition = &editor.TransitionSpec{Kind: "wipe", DurationMS: 800}
	p.Tracks = []editor.TimelineTrack{p.Tracks[0], p.Tracks[len(p.Tracks)-1]}
	soft, err := BuildTimeline(p, "soft.mp4", nil, "embedded")
	if err != nil {
		t.Fatal(err)
	}
	run(soft.Args...)
	info, err := Probe(context.Background(), filepath.Join(dir, "soft.mp4"))
	if err != nil || info.SubtitleCodec != "mov_text" || strings.Contains(soft.FilterComplex, "subtitles=") {
		t.Fatalf("expected selectable subtitles: %+v %v", info, err)
	}
	wipe := run("-ss", "0.4", "-i", "soft.mp4", "-vframes", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
	if len(wipe) < 640*360*3 || wipe[3*(180*640+100)] < 150 || wipe[3*(180*640+540)] > 20 {
		t.Fatal("wipe should reveal only the left half at its midpoint")
	}
	off, err := BuildTimeline(p, "clean.mp4", nil, "off")
	if err != nil || off.Subtitles != "" || strings.Contains(off.FilterComplex, "subtitles=") {
		t.Fatal("expected no subtitles")
	}
}

func TestRenderNoBlackFlashWhenVideoShorterThanSlot(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip(bin + " unavailable")
		}
	}
	dir := t.TempDir()
	run := func(args ...string) []byte {
		cmd := exec.Command("ffmpeg", append([]string{"-loglevel", "error"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("ffmpeg failed: %s %v", out, err)
		}
		return out
	}
	run("-f", "lavfi", "-i", "color=c=red:s=320x568:d=1", "-c:v", "libx264", "short_red.mp4")
	run("-f", "lavfi", "-i", "color=c=blue:s=320x568:d=1", "-c:v", "libx264", "blue.mp4")
	p := editor.Project{
		Title:  "NoBlackFlash",
		Width:  320,
		Height: 568,
		FPS:    25,
		Tracks: []editor.TimelineTrack{
			{Kind: editor.TrackVideo, Clips: []editor.TimelineClip{
				{MediaURL: "short_red.mp4", StartMS: 0, DurationMS: 2000, TrimInMS: 0, TrimOutMS: 2000, Volume: 0},
				{MediaURL: "blue.mp4", StartMS: 2000, DurationMS: 1000, TrimInMS: 0, TrimOutMS: 1000, Volume: 0},
			}},
		},
	}
	plan, err := BuildTimeline(p, "noblack.mp4", nil, "off")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("ffmpeg", plan.Args...)
	cmd.Dir = dir
	renderLog, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("render failed: %s %v", renderLog, err)
	}
	if strings.Contains(string(renderLog), "black_start:") {
		t.Fatalf("unexpected black interval when holding last frame: %s", renderLog)
	}
	held := run("-ss", "1.6", "-i", "noblack.mp4", "-vframes", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
	if len(held) < 3 || held[0] < 180 || held[2] > 40 {
		t.Fatalf("expected held red frame at 1.6s, got rgb=(%d,%d,%d)", held[0], held[1], held[2])
	}
}

func TestSubtitleWrapKeepsCJKInsideFrame(t *testing.T) {
	long := "发小们一沓一沓往外掏钱吃喝玩乐，你缩在墙角找插座，听着风扇呼呼转，默默指挥大模型重写Minecraft。"
	p := editor.Project{Width: 1080, Height: 1920, SubtitleStyle: &editor.SubtitleStyle{FontSize: 42}, Tracks: []editor.TimelineTrack{
		{Kind: editor.TrackSubtitle, Clips: []editor.TimelineClip{{Text: long, StartMS: 0, DurationMS: 5000}}},
	}}
	ass := subtitles(p)
	if !strings.Contains(ass, `\N`) || !strings.Contains(ass, ",90,90,") {
		t.Fatalf("expected wrapped subtitle with 90px side margins: %s", ass)
	}
	for _, line := range strings.Split(wrapSubtitleText(long, 21), "\n") {
		if len([]rune(line)) > 21 {
			t.Fatalf("line too long (%d): %s", len([]rune(line)), line)
		}
	}
}
