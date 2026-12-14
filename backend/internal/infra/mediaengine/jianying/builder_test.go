package jianying

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
)

type memBlobReader struct {
	objects map[string][]byte
}

func (m memBlobReader) GetStream(_ context.Context, key string) (io.ReadCloser, error) {
	b, ok := m.objects[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

func TestBuildAndValidateDraftZipRealMediaAndRejectsLegacyStub(t *testing.T) {
	pngBytes := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{0x01}, 32)...)
	mp4Bytes := append([]byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2'}, bytes.Repeat([]byte{0x02}, 20)...)
	wavBytes := append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), bytes.Repeat([]byte{0x03}, 24)...)

	blob := memBlobReader{
		objects: map[string][]byte{
			"outputs/ws_1/clip_img.png": pngBytes,
			"outputs/ws_1/clip_vid.mp4": mp4Bytes,
			"assets/ws_1/vo_1/v1.wav":   wavBytes,
		},
	}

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
					{ID: "clip_img", Label: "概念图", MediaURL: "/api/v1/media/outputs/ws_1/clip_img.png", StartMS: 0, DurationMS: 2000, TrimInMS: 0, TrimOutMS: 2000, Volume: 1},
					{ID: "clip_vid", Label: "开场镜头", MediaURL: "/api/v1/media/outputs/ws_1/clip_vid.mp4", StartMS: 2000, DurationMS: 3000, TrimInMS: 0, TrimOutMS: 3000, Volume: 1},
				},
			},
			{
				ID:   "tr_a",
				Kind: editor.TrackVoice,
				Name: "配音轨",
				Clips: []editor.TimelineClip{
					{ID: "vo_1", Label: "旁白", MediaURL: "/api/v1/media/assets/ws_1/vo_1/v1.wav", StartMS: 0, DurationMS: 2500, TrimInMS: 0, TrimOutMS: 2500, Volume: 1},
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

	builder := NewBuilderWithBlob(blob)
	rawZip, err := builder.BuildZip(context.Background(), proj)
	if err != nil {
		t.Fatalf("BuildZip failed: %v", err)
	}
	if err := ValidateDraftZip(rawZip, proj); err != nil {
		t.Fatalf("ValidateDraftZip failed: %v", err)
	}

	// Verify real media headers and image/video material types in ZIP
	zr, err := zip.NewReader(bytes.NewReader(rawZip), int64(len(rawZip)))
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		byName[f.Name] = b
	}
	if !bytes.Equal(byName["assets/video/clip_img.png"], pngBytes) {
		t.Fatalf("expected real png bytes in zip")
	}
	if !bytes.Equal(byName["assets/video/clip_vid.mp4"], mp4Bytes) {
		t.Fatalf("expected real mp4 bytes in zip")
	}
	if !bytes.Equal(byName["assets/audio/vo_1.wav"], wavBytes) {
		t.Fatalf("expected real wav bytes in zip")
	}
	if !strings.Contains(string(byName["draft_content.json"]), `"type": "photo"`) {
		t.Fatalf("expected image clip exported with Jianying material type photo")
	}

	// Legacy s3:// or host paths must be rejected rather than emitting stub bytes
	legacyProj := proj
	legacyProj.Tracks = []editor.TimelineTrack{
		{
			ID:   "tr_v",
			Kind: editor.TrackVideo,
			Name: "视频轨",
			Clips: []editor.TimelineClip{
				{ID: "bad", Label: "legacy", MediaURL: "s3://studio/legacy/fake.mp4", StartMS: 0, DurationMS: 1000, TrimOutMS: 1000, Volume: 1},
			},
		},
	}
	if _, err := builder.BuildZip(context.Background(), legacyProj); err == nil {
		t.Fatal("expected legacy s3:// media clip export to fail rather than emit stubs")
	} else if !strings.Contains(err.Error(), "s3://") {
		t.Fatalf("expected actionable error message, got %v", err)
	}

	// Empty voice/bgm clip MediaURL is skipped cleanly instead of failing export
	emptyVoiceProj := proj
	emptyVoiceProj.Tracks = append(emptyVoiceProj.Tracks[:1], editor.TimelineTrack{
		ID:   "tr_vo_empty",
		Kind: editor.TrackVoice,
		Name: "配音轨",
		Clips: []editor.TimelineClip{
			{ID: "vo_empty", Label: "待配音", MediaURL: "", StartMS: 0, DurationMS: 1000, TrimOutMS: 1000, Volume: 1},
		},
	})
	if _, err := builder.BuildZip(context.Background(), emptyVoiceProj); err != nil {
		t.Fatalf("expected empty voice clip to be skipped cleanly, got %v", err)
	}
}
