package audio

import (
	"strings"
	"testing"
)

func TestVoiceCloneBoundsAndSRTVTTFormat(t *testing.T) {
	if err := ValidateVoiceClone("品牌女声", "s3://ref/sample.wav", 8.5, "dept"); err != nil {
		t.Fatalf("expected valid 8.5s clone, got %v", err)
	}
	if err := ValidateVoiceClone("太短", "s3://ref/short.wav", 2.0, "self"); err == nil {
		t.Fatal("expected error for <5s clone audio")
	}

	segs := []TranscriptSegment{
		{
			ID:      "seg_1",
			Speaker: "旁白",
			Text:    "欢迎来到映创工作室。",
			StartMS: 500,
			EndMS:   2850,
			Words: []WordTimestamp{
				{Word: "欢迎", StartMS: 500, EndMS: 900},
				{Word: "来到", StartMS: 900, EndMS: 1400},
			},
		},
	}
	if err := ValidateTranscriptSegments(segs); err != nil {
		t.Fatalf("expected valid segments, got %v", err)
	}

	srt := FormatSRT(segs)
	if !strings.Contains(srt, "00:00:00,500 --> 00:00:02,850") || !strings.Contains(srt, "[旁白] 欢迎来到映创工作室。") {
		t.Fatalf("unexpected SRT output:\n%s", srt)
	}

	vtt := FormatVTT(segs)
	if !strings.HasPrefix(vtt, "WEBVTT\n\n") || !strings.Contains(vtt, "00:00:00.500 --> 00:00:02.850") {
		t.Fatalf("unexpected VTT output:\n%s", vtt)
	}
}
