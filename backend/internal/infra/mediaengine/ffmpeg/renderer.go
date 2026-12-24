package ffmpeg

import (
	"fmt"
	"math"
	"path"
	"sort"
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
	Subtitles          string   `json:"-"`
	Args               []string `json:"args"`
	FilterComplex      string   `json:"filter_complex"`
	ExpectedDurationMS int      `json:"expected_duration_ms"`
}

type ProbeSummary struct {
	BlackIntervals   int     `json:"black_intervals"`
	SilenceIntervals int     `json:"silence_intervals"`
	VideoCodec       string  `json:"video_codec"`
	AudioCodec       string  `json:"audio_codec"`
	SubtitleCodec    string  `json:"subtitle_codec,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	DurationMS       int     `json:"duration_ms"`
	MeanVolumeDB     float64 `json:"mean_volume_db,omitempty"`
}

func sec(ms int) string { return fmt.Sprintf("%.3f", float64(ms)/1000) }

// envelope uses clip-local time. Outside the keyed interval, hold the nearest value.
func envelope(c editor.TimelineClip, property, clock string, fallback float64) string {
	var keys []editor.KeyframeSpec
	for _, k := range c.Keyframes {
		if k.Property == property {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return fmt.Sprintf("%.6f", fallback)
	}
	sort.SliceStable(keys, func(i, j int) bool { return keys[i].TimeMS < keys[j].TimeMS })
	expr := fmt.Sprintf("%.6f", keys[len(keys)-1].Value)
	for i := len(keys) - 2; i >= 0; i-- {
		a, b := keys[i], keys[i+1]
		if b.TimeMS == a.TimeMS {
			continue
		}
		expr = fmt.Sprintf("if(lt(%s,%s),%.6f+(%.6f)*max(0,%s-%s)/%s,%s)", clock, sec(b.TimeMS), a.Value, b.Value-a.Value, clock, sec(a.TimeMS), sec(b.TimeMS-a.TimeMS), expr)
	}
	return expr
}

// Use identical voice windows in the browser and renderer, including attack and release.
func duckGain(p editor.Project) string {
	windows := editor.ComputeBgmDuckingWindows(p)
	var spans []string
	for _, w := range windows {
		spans = append(spans, fmt.Sprintf("between(t,%s,%s)", sec(w.StartMS), sec(w.EndMS)))
	}
	if len(spans) == 0 {
		return "1"
	}
	return fmt.Sprintf("if(%s,%.6f,1)", strings.Join(spans, "+"), min(1.0, max(.05, math.Pow(10, p.Ducking.TargetDB/20))))
}

func assTime(ms int) string {
	return fmt.Sprintf("%d:%02d:%02d.%02d", ms/3600000, ms/60000%60, ms/1000%60, ms/10%100)
}
func hexToASSColor(hex, fallback string) string {
	clean := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(clean) != 6 {
		return fallback
	}
	for _, r := range clean {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return fallback
		}
	}
	rr, gg, bb := strings.ToUpper(clean[0:2]), strings.ToUpper(clean[2:4]), strings.ToUpper(clean[4:6])
	return "&H00" + bb + gg + rr
}

func atempoChain(speed float64) string {
	if speed <= 0 || math.Abs(speed-1.0) < 0.001 {
		return ""
	}
	var parts []string
	rem := speed
	for rem > 2.0 {
		parts = append(parts, "atempo=2.000")
		rem /= 2.0
	}
	for rem < 0.5 {
		parts = append(parts, "atempo=0.500")
		rem /= 0.5
	}
	if math.Abs(rem-1.0) >= 0.001 {
		parts = append(parts, fmt.Sprintf("atempo=%.3f", rem))
	}
	return strings.Join(parts, ",")
}

// wrapSubtitleText inserts hard line breaks so long CJK lines stay inside the frame.
func wrapSubtitleText(text string, maxRunes int) string {
	if maxRunes < 4 {
		return text
	}
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		runes := []rune(strings.TrimSpace(para))
		for len(runes) > maxRunes {
			cut := maxRunes
			for i := maxRunes; i > maxRunes/2; i-- {
				if strings.ContainsRune("，。！？、；：,.!?;: ", runes[i-1]) {
					cut = i
					break
				}
			}
			out = append(out, strings.TrimSpace(string(runes[:cut])))
			runes = []rune(strings.TrimSpace(string(runes[cut:])))
		}
		out = append(out, string(runes))
	}
	return strings.Join(out, "\n")
}

func subtitles(p editor.Project) string {
	fontName := "Noto Sans CJK SC"
	fontSize := max(14, p.Height/20)
	primary := "&H00FFFFFF"
	outlineColor := "&H00000000"
	alignment := 2
	marginV := p.Height / 14
	if st := p.SubtitleStyle; st != nil {
		if strings.TrimSpace(st.FontName) != "" {
			fontName = strings.NewReplacer(",", " ", "\n", " ", "\r", " ").Replace(strings.TrimSpace(st.FontName))
		}
		if st.FontSize >= 8 && st.FontSize <= 200 {
			fontSize = st.FontSize
		}
		primary = hexToASSColor(st.PrimaryColor, primary)
		outlineColor = hexToASSColor(st.OutlineColor, outlineColor)
		if st.Alignment >= 1 && st.Alignment <= 9 {
			alignment = st.Alignment
		}
		if st.MarginV >= 0 && st.MarginV <= p.Height {
			marginV = st.MarginV
		}
	}
	marginLR := max(10, p.Width/12)
	maxRunes := max(4, (p.Width-2*marginLR)/fontSize)
	var lines strings.Builder
	for _, tr := range p.Tracks {
		if tr.Muted || tr.Kind != editor.TrackSubtitle {
			continue
		}
		for _, c := range tr.Clips {
			text := strings.TrimSpace(c.Text)
			if text == "" {
				continue
			}
			text = wrapSubtitleText(text, maxRunes)
			text = strings.NewReplacer("\r", "", "\n", `\N`, `\`, "＼", "{", "｛", "}", "｝").Replace(text)
			fmt.Fprintf(&lines, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s\n", assTime(c.StartMS), assTime(c.StartMS+c.DurationMS), text)
		}
	}
	if lines.Len() == 0 {
		return ""
	}
	outline := max(1, fontSize/24)
	return fmt.Sprintf(`[Script Info]
ScriptType: v4.00+
PlayResX: %d
PlayResY: %d

[V4+ Styles]
Format: Name,Fontname,Fontsize,PrimaryColour,SecondaryColour,OutlineColour,BackColour,Bold,Italic,Underline,StrikeOut,ScaleX,ScaleY,Spacing,Angle,BorderStyle,Outline,Shadow,Alignment,MarginL,MarginR,MarginV,Encoding
Style: Default,%s,%d,%s,%s,%s,&H00000000,0,0,0,0,100,100,0,0,1,%d,0,%d,%d,%d,%d,1

[Events]
Format: Layer,Start,End,Style,Name,MarginL,MarginR,MarginV,Effect,Text
%s`, p.Width, p.Height, fontName, fontSize, primary, primary, outlineColor, outline, alignment, marginLR, marginLR, marginV, lines.String())
}

// MasteringOptions enables zero-cost local CPU post-processing filters on rendered MP4 outputs.
type MasteringOptions struct {
	Deflicker bool
	Loudnorm  bool
}

func BuildRenderPlan(p editor.Project, outputPath string) (*RenderPlan, error) {
	return BuildTimelineWithOptions(p, outputPath, nil, "burn", MasteringOptions{})
}

// sourceAudio identifies videos with an actual audio stream. The worker probes each input.
func BuildTimeline(p editor.Project, outputPath string, sourceAudio map[string]bool, subtitleMode string) (*RenderPlan, error) {
	return BuildTimelineWithOptions(p, outputPath, sourceAudio, subtitleMode, MasteringOptions{})
}

// BuildTimelineWithOptions builds an FFmpeg render plan with optional CPU-only deflicker and loudnorm mastering.
func BuildTimelineWithOptions(p editor.Project, outputPath string, sourceAudio map[string]bool, subtitleMode string, opts MasteringOptions) (*RenderPlan, error) {
	if err := editor.ValidateProject(&p); err != nil {
		return nil, err
	}
	if strings.TrimSpace(outputPath) == "" {
		return nil, editor.ErrValidation("output_path", "输出路径为空")
	}
	total := editor.ComputeTotalDurationMS(p)
	if total <= 0 {
		return nil, editor.ErrValidation("tracks_json", "时间轴为空")
	}
	end := sec(total)
	args := []string{"-nostdin", "-hide_banner", "-nostats", "-loglevel", "info"}
	filters := []string{fmt.Sprintf("color=black:s=%dx%d:r=%d:d=%s[base0]", p.Width, p.Height, p.FPS, end)}
	idx, layers := 0, 0
	sounds := []string{}
	duck := duckGain(p)
	for _, track := range p.Tracks {
		if track.Muted || track.Kind == editor.TrackSubtitle {
			continue
		}
		for _, c := range track.Clips {
			if strings.TrimSpace(c.MediaURL) == "" {
				return nil, editor.ErrValidation("media_url", "缺少素材："+c.Label)
			}
			speed := c.Speed
			if speed <= 0 {
				speed = 1.0
			}
			isOverlay := track.Kind == editor.TrackOverlay
			video := track.Kind == editor.TrackVideo || isOverlay
			stillImage := video && isStillImageURL(c.MediaURL)
			outDurMS := min(c.DurationMS, c.TrimOutMS-c.TrimInMS)
			if !stillImage && math.Abs(speed-1.0) >= 0.001 {
				srcMS := min(c.TrimOutMS-c.TrimInMS, int(math.Round(float64(c.DurationMS)*speed)))
				if srcMS > 0 {
					outDurMS = srcMS
				}
			}
			duration := sec(outDurMS)
			if stillImage {
				args = append(args, "-loop", "1", "-framerate", fmt.Sprint(p.FPS))
			} else {
				args = append(args, "-ss", sec(c.TrimInMS))
			}
			args = append(args, "-t", duration, "-i", c.MediaURL)
			if video {
				ptsExpr := "PTS-STARTPTS"
				if !stillImage && math.Abs(speed-1.0) >= 0.001 {
					ptsExpr = fmt.Sprintf("(PTS-STARTPTS)/%.4f", speed)
				}
				picture := fmt.Sprintf("[%d:v]setpts=%s,fps=%d,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:black", idx, ptsExpr, p.FPS, p.Width, p.Height, p.Width, p.Height)
				if stillImage && !isOverlay && len(c.Keyframes) == 0 {
					totalFrames := max(1, int(math.Round(float64(outDurMS)*float64(p.FPS)/1000.0)))
					switch layers % 3 {
					case 0:
						picture += fmt.Sprintf(",zoompan=z='1+0.08*min(1,in/%d)':x='iw/2-(iw/zoom/2)':y='ih/2-(ih/zoom/2)':d=1:s=%dx%d:fps=%d", totalFrames, p.Width, p.Height, p.FPS)
					case 1:
						picture += fmt.Sprintf(",zoompan=z='1.08-0.08*min(1,in/%d)':x='iw/2-(iw/zoom/2)':y='ih/2-(ih/zoom/2)':d=1:s=%dx%d:fps=%d", totalFrames, p.Width, p.Height, p.FPS)
					default:
						picture += fmt.Sprintf(",zoompan=z='1.06':x='(iw-iw/zoom)*min(1,in/%d)':y='ih/2-(ih/zoom/2)':d=1:s=%dx%d:fps=%d", totalFrames, p.Width, p.Height, p.FPS)
					}
				}
				picture += ",setsar=1,format=yuva420p"
				if isOverlay {
					picture = fmt.Sprintf("[%d:v]setpts=%s,fps=%d,scale=%d:%d:force_original_aspect_ratio=decrease,setsar=1,format=yuva420p", idx, ptsExpr, p.FPS, p.Width, p.Height)
				}
				if trans := c.Transition; trans != nil && trans.DurationMS > 0 && trans.Kind != "none" {
					switch trans.Kind {
					case "wipe":
						picture += ",geq=lum='lum(X,Y)':cb='cb(X,Y)':cr='cr(X,Y)':a='alpha(X,Y)*lt(X,W*T/" + sec(trans.DurationMS) + ")'"
					case "cross_dissolve":
						picture += ",fade=t=in:st=0:d=" + sec(trans.DurationMS) + ":alpha=1"
					case "fade_black":
						picture += ",fade=t=in:st=0:d=" + sec(trans.DurationMS)
					default:
						return nil, editor.ErrValidation("transition", "不支持的转场效果")
					}
				}
				clock := "(t-" + sec(c.StartMS) + ")"
				x, y := "0", "0"
				if len(c.Keyframes) > 0 {
					x = envelope(c, "x", clock, 0)
					y = envelope(c, "y", clock, 0)
					scale := envelope(c, "scale", "t", 1)
					if scale != "1.000000" {
						picture += fmt.Sprintf(",scale=w='max(2,trunc(iw*clip(%s,0.01,4)/2)*2)':h=-2:eval=frame", scale)
					}
					opacity := envelope(c, "opacity", "T", 1)
					if opacity != "1.000000" {
						picture += ",geq=lum='lum(X,Y)':cb='cb(X,Y)':cr='cr(X,Y)':a='alpha(X,Y)*clip(" + opacity + ",0,1)'"
					}
				}
				filters = append(filters, picture+fmt.Sprintf(",setpts=PTS+%s/TB[pic%d]", sec(c.StartMS), idx))
				eofMode := "eof_action=repeat:repeatlast=1"
				if isOverlay {
					eofMode = "eof_action=pass:repeatlast=0"
				}
				filters = append(filters, fmt.Sprintf("[base%d][pic%d]overlay=x='%s':y='%s':%s:enable='gte(t,%s)*lt(t,%s)'[base%d]", layers, idx, x, y, eofMode, sec(c.StartMS), sec(c.StartMS+c.DurationMS), layers+1))
				layers++
			}
			if !video || sourceAudio[c.MediaURL] {
				label := fmt.Sprintf("[sound%d]", idx)
				gain := envelope(c, "volume", "t", c.Volume)
				tempo := atempoChain(speed)
				tempoFilter := ""
				if tempo != "" {
					tempoFilter = tempo + ","
				}
				chain := fmt.Sprintf("[%d:a]asetpts=PTS-STARTPTS,%saresample=48000,aformat=channel_layouts=stereo,volume='clip(%s,0,2)':eval=frame,adelay=%d|%d", idx, tempoFilter, gain, c.StartMS, c.StartMS)
				if track.Kind == editor.TrackBGM && duck != "1" {
					chain += ",volume='" + duck + "':eval=frame"
				}
				filters = append(filters, chain+",apad,atrim=duration="+end+label)
				sounds = append(sounds, label)
			}
			idx++
		}
	}
	if layers == 0 {
		return nil, editor.ErrValidation("tracks_json", "至少需要一个有效视频片段")
	}
	ass := subtitles(p)
	final := "format=yuv420p,blackdetect=d=0.4"
	if opts.Deflicker {
		final = "deflicker=mode=pm:size=5," + final
	}
	if subtitleMode == "off" {
		ass = ""
	}
	embedded := ass != "" && subtitleMode == "embedded"
	if ass != "" && !embedded {
		final = "subtitles=timeline.ass," + final
	}
	filters = append(filters, fmt.Sprintf("[base%d]%s[vout]", layers, final))
	if len(sounds) == 0 {
		args = append(args, "-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=48000")
	} else {
		audioChain := fmt.Sprintf("amix=inputs=%d:duration=longest:dropout_transition=0,volume=%d", len(sounds), len(sounds))
		if opts.Loudnorm {
			audioChain += ",loudnorm=I=-16:TP=-1.5:LRA=11"
		}
		audioChain += ",silencedetect=n=-55dB:d=0.5[aout]"
		filters = append(filters, strings.Join(sounds, "")+audioChain)
	}
	graph := strings.Join(filters, ";")
	audio := "[aout]"
	if len(sounds) == 0 {
		audio = fmt.Sprintf("%d:a", idx)
		idx++
	}
	if embedded {
		args = append(args, "-i", "timeline.ass")
	}
	args = append(args, "-filter_complex", graph, "-map", "[vout]", "-map", audio)
	if embedded {
		args = append(args, "-map", fmt.Sprintf("%d:s:0", idx), "-c:s", "mov_text")
	}
	args = append(args, "-t", end, "-c:a", "aac", "-b:a", "192k", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-y", outputPath)
	return &RenderPlan{Args: args, FilterComplex: graph, ExpectedDurationMS: total, Subtitles: ass}, nil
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
	if diff > 100 {
		return fmt.Errorf("duration mismatch beyond 100ms tolerance: got %dms, want %dms", probe.DurationMS, wantMS)
	}
	return nil
}
