package audio

import (
	"fmt"
	"strings"
)

const (
	MinCloneDurationSec = 5.0
	MaxCloneDurationSec = 15.0
)

func ValidateVoiceClone(name, refURL string, durationSec float64, scope string) error {
	if strings.TrimSpace(name) == "" {
		return ErrInvalidInput("name", "音色名称不能为空")
	}
	if strings.TrimSpace(refURL) == "" {
		return ErrInvalidInput("reference_audio_url", "零样本克隆必须提供参考干音文件地址")
	}
	if durationSec < MinCloneDurationSec || durationSec > MaxCloneDurationSec {
		return ErrInvalidInput("reference_duration_sec", "零样本音色克隆要求参考干音时长在 5 至 15 秒之间")
	}
	switch scope {
	case "", "self", "group", "dept", "company":
		return nil
	default:
		return ErrInvalidInput("scope", "音色共享范围仅支持 self、group、dept 或 company")
	}
}

func ValidateDubbingLine(line DubbingLine) error {
	if strings.TrimSpace(line.VoiceID) == "" {
		return ErrInvalidInput("voice_id", "必须为配音台词绑定音色")
	}
	if strings.TrimSpace(line.Text) == "" {
		return ErrInvalidInput("text", "配音台词正文不能为空")
	}
	if line.Speed != 0 && (line.Speed < 0.5 || line.Speed > 2.0) {
		return ErrInvalidInput("speed", "语速倍率需在 0.5 至 2.0 之间")
	}
	if line.PauseMS < 0 || line.PauseMS > 10000 {
		return ErrInvalidInput("pause_ms", "句末停顿毫秒数需在 0 至 10000 之间")
	}
	return nil
}

func ValidateTranscriptSegments(segs []TranscriptSegment) error {
	for i, s := range segs {
		if s.StartMS < 0 || s.EndMS < s.StartMS {
			return ErrInvalidInput("segments_json", fmt.Sprintf("第 %d 条字幕起止毫秒时间无效", i+1))
		}
		for _, w := range s.Words {
			if w.StartMS < s.StartMS || w.EndMS < w.StartMS || w.EndMS > s.EndMS {
				return ErrInvalidInput("segments_json.words", fmt.Sprintf("第 %d 条字幕的字级时间戳越界", i+1))
			}
		}
	}
	return nil
}

func formatTimestamp(ms int, commaSep string) string {
	if ms < 0 {
		ms = 0
	}
	hrs := ms / 3600000
	ms %= 3600000
	mins := ms / 60000
	ms %= 60000
	secs := ms / 1000
	rem := ms % 1000
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", hrs, mins, secs, commaSep, rem)
}

// FormatSRT compiles segments into standard SubRip (.srt) text.
func FormatSRT(segs []TranscriptSegment) string {
	var b strings.Builder
	for idx, s := range segs {
		text := strings.TrimSpace(s.Text)
		if strings.TrimSpace(s.Speaker) != "" {
			text = fmt.Sprintf("[%s] %s", strings.TrimSpace(s.Speaker), text)
		}
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n",
			idx+1,
			formatTimestamp(s.StartMS, ","),
			formatTimestamp(s.EndMS, ","),
			text,
		)
	}
	return b.String()
}

// FormatVTT compiles segments into standard WebVTT (.vtt) text.
func FormatVTT(segs []TranscriptSegment) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for _, s := range segs {
		text := strings.TrimSpace(s.Text)
		if strings.TrimSpace(s.Speaker) != "" {
			text = fmt.Sprintf("<v %s>%s", strings.TrimSpace(s.Speaker), text)
		}
		fmt.Fprintf(&b, "%s --> %s\n%s\n\n",
			formatTimestamp(s.StartMS, "."),
			formatTimestamp(s.EndMS, "."),
			text,
		)
	}
	return b.String()
}
