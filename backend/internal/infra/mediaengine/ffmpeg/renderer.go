package ffmpeg

import (
	"fmt"
	"path"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
)

func isStillImageURL(raw string) bool {
	clean := strings.ToLower(strings.Split(strings.TrimSpace(raw), "?")[0])
	switch path.Ext(clean) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp":
		return true
	default:
		return false
	}
}

type RenderPlan struct {
	Args               []string `json:"args"`
	FilterComplex      string   `json:"filter_complex"`
	ExpectedDurationMS int      `json:"expected_duration_ms"`
}

type ProbeSummary struct {
	VideoCodec   string  `json:"video_codec"`
	AudioCodec   string  `json:"audio_codec"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	DurationMS   int     `json:"duration_ms"`
	MeanVolumeDB float64 `json:"mean_volume_db"`
}

// BuildRenderPlan generates deterministic FFmpeg CLI args with H.264/AAC and optional BGM sidechain ducking.
func BuildRenderPlan(proj editor.Project, outputPath string) (*RenderPlan, error) {
	if err := editor.ValidateProject(&proj); err != nil {
		return nil, err
	}
	if strings.TrimSpace(outputPath) == "" {
		return nil, editor.ErrValidation("output_path", "输出文件路径不能为空")
	}
	totalMS := editor.ComputeTotalDurationMS(proj)
	if totalMS <= 0 {
		return nil, editor.ErrValidation("tracks_json", "时间轴无有效片段")
	}

	var args []string
	var filters []string
	inputIdx := 0

	var videoCount, voiceCount, bgmCount int
	for _, tr := range proj.Tracks {
		for _, clip := range tr.Clips {
			if tr.Kind == editor.TrackSubtitle || strings.TrimSpace(clip.MediaURL) == "" {
				continue
			}
			if tr.Kind == editor.TrackVideo && isStillImageURL(clip.MediaURL) {
				args = append(args,
					"-loop", "1",
					"-t", fmt.Sprintf("%.3f", float64(clip.DurationMS)/1000.0),
					"-i", clip.MediaURL,
				)
			} else {
				args = append(args,
					"-ss", fmt.Sprintf("%.3f", float64(clip.TrimInMS)/1000.0),
					"-t", fmt.Sprintf("%.3f", float64(clip.DurationMS)/1000.0),
					"-i", clip.MediaURL,
				)
			}
			switch tr.Kind {
			case editor.TrackVideo:
				filters = append(filters, fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,fps=%d[v%d]",
					inputIdx, proj.Width, proj.Height, proj.Width, proj.Height, proj.FPS, videoCount))
				videoCount++
			case editor.TrackVoice:
				filters = append(filters, fmt.Sprintf("[%d:a]adelay=%d|%d,volume=%.2f[vo%d]",
					inputIdx, clip.StartMS, clip.StartMS, clip.Volume, voiceCount))
				voiceCount++
			case editor.TrackBGM:
				filters = append(filters, fmt.Sprintf("[%d:a]adelay=%d|%d,volume=%.2f[bgm%d]",
					inputIdx, clip.StartMS, clip.StartMS, clip.Volume, bgmCount))
				bgmCount++
			}
			inputIdx++
		}
	}

	if videoCount == 0 {
		return nil, editor.ErrValidation("tracks_json", "至少需要一个有效视频片段")
	}

	vInputs := make([]string, 0, videoCount)
	for i := 0; i < videoCount; i++ {
		vInputs = append(vInputs, fmt.Sprintf("[v%d]", i))
	}
	filters = append(filters, fmt.Sprintf("%sconcat=n=%d:v=1:a=0[vout]", strings.Join(vInputs, ""), videoCount))

	hasAudio := voiceCount > 0 || bgmCount > 0
	if voiceCount > 0 && bgmCount > 0 && proj.Ducking.Enabled {
		filters = append(filters, fmt.Sprintf("[bgm0][vo0]sidechaincompress=threshold=0.03:ratio=6:attack=%d:release=%d[bgm_ducked]",
			max(1, proj.Ducking.AttackMS), max(1, proj.Ducking.ReleaseMS)))
		filters = append(filters, "[vo0][bgm_ducked]amix=inputs=2:duration=longest[aout]")
	} else if voiceCount > 0 {
		voInputs := make([]string, 0, voiceCount)
		for i := 0; i < voiceCount; i++ {
			voInputs = append(voInputs, fmt.Sprintf("[vo%d]", i))
		}
		filters = append(filters, fmt.Sprintf("%samix=inputs=%d:duration=longest[aout]", strings.Join(voInputs, ""), voiceCount))
	} else if bgmCount > 0 {
		filters = append(filters, "[bgm0]anull[aout]")
	}

	filterComplex := strings.Join(filters, ";")
	if !hasAudio {
		nullAudioIdx := inputIdx
		args = append(args, "-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=48000")
		args = append(args, "-filter_complex", filterComplex, "-map", "[vout]", "-map", fmt.Sprintf("%d:a", nullAudioIdx), "-shortest", "-c:a", "aac")
	} else {
		args = append(args, "-filter_complex", filterComplex, "-map", "[vout]", "-map", "[aout]", "-c:a", "aac", "-b:a", "192k")
	}
	args = append(args, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-y", outputPath)

	return &RenderPlan{
		Args:               args,
		FilterComplex:      filterComplex,
		ExpectedDurationMS: totalMS,
	}, nil
}

// ValidateProbeSummary enforces AC-08 stream integrity (H.264 video + AAC audio + duration alignment).
func ValidateProbeSummary(probe ProbeSummary, proj editor.Project) error {
	if !strings.EqualFold(probe.VideoCodec, "h264") {
		return fmt.Errorf("expected h264 video stream, got %q", probe.VideoCodec)
	}
	if !strings.EqualFold(probe.AudioCodec, "aac") {
		return fmt.Errorf("expected aac audio stream, got %q", probe.AudioCodec)
	}
	if probe.Width != proj.Width || probe.Height != proj.Height {
		return fmt.Errorf("resolution mismatch: got %dx%d, want %dx%d", probe.Width, probe.Height, proj.Width, proj.Height)
	}
	wantMS := editor.ComputeTotalDurationMS(proj)
	diff := probe.DurationMS - wantMS
	if diff < 0 {
		diff = -diff
	}
	if diff > 250 {
		return fmt.Errorf("duration mismatch beyond 250ms tolerance: got %dms, want %dms", probe.DurationMS, wantMS)
	}
	return nil
}
