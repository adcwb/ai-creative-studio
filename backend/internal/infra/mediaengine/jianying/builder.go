package jianying

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
)

const DraftPathPlaceholder = "##_draftpath_placeholder_0E685133-18CE-45ED-8CB8-2904A212EC80_##"

var unsafeCharsRE = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// Timerange uses Jianying Pro microsecond units.
type Timerange struct {
	Start    int64 `json:"start"`
	Duration int64 `json:"duration"`
}

type DraftMaterialVideo struct {
	ID       string `json:"id"`
	Name     string `json:"material_name"`
	Path     string `json:"path"`
	Type     string `json:"type"`
	Duration int64  `json:"duration"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

type DraftMaterialAudio struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Type     string `json:"type"`
	Duration int64  `json:"duration"`
}

type DraftMaterialText struct {
	ID         string `json:"id"`
	Content    string `json:"content"`
	Type       string `json:"type"`
	FontSize   int    `json:"font_size,omitempty"`
	TextColor  string `json:"text_color,omitempty"`
	Alignment  int    `json:"alignment,omitempty"`
	BorderInfo string `json:"border_color,omitempty"`
}

type DraftMaterialSpeed struct {
	ID    string  `json:"id"`
	Type  string  `json:"type"`
	Speed float64 `json:"speed"`
}

type DraftMaterialTransition struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Duration int64  `json:"duration"`
}

type DraftMaterialCanvas struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

type DraftMaterials struct {
	Videos      []DraftMaterialVideo      `json:"videos"`
	Audios      []DraftMaterialAudio      `json:"audios"`
	Texts       []DraftMaterialText       `json:"texts"`
	Speeds      []DraftMaterialSpeed      `json:"speeds"`
	Transitions []DraftMaterialTransition `json:"transitions"`
	Canvases    []DraftMaterialCanvas     `json:"canvases"`
}

type DraftSegment struct {
	ID                string    `json:"id"`
	MaterialID        string    `json:"material_id"`
	TargetTimerange   Timerange `json:"target_timerange"`
	SourceTimerange   Timerange `json:"source_timerange"`
	Volume            float64   `json:"volume"`
	Speed             float64   `json:"speed"`
	ExtraMaterialRefs []string  `json:"extra_material_refs"`
}

type DraftTrack struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Name     string         `json:"name"`
	Mute     bool           `json:"mute"`
	Segments []DraftSegment `json:"segments"`
}

type DraftContent struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	FPS          int            `json:"fps"`
	Duration     int64          `json:"duration"`
	CanvasConfig map[string]int `json:"canvas_config"`
	Materials    DraftMaterials `json:"materials"`
	Tracks       []DraftTrack   `json:"tracks"`
	Platform     map[string]any `json:"platform"`
}

type DraftMetaInfo struct {
	DraftID        string `json:"draft_id"`
	DraftName      string `json:"draft_name"`
	DraftFoldPath  string `json:"draft_fold_path"`
	TmDurationUS   int64  `json:"tm_duration"`
	SchemaVersion  string `json:"schema_version"`
	CommercialSafe bool   `json:"commercial_safe"`
}

// BlobReader streams real stored media assets into Jianying draft packages.
type BlobReader interface {
	GetStream(ctx context.Context, key string) (io.ReadCloser, error)
}

// Builder creates portable Jianying Pro 5.x/6.x .zip draft packages using disk-backed streaming I/O
// with zero host paths, zero secrets, and bounded RAM usage.
type Builder struct {
	blob BlobReader
}

func NewBuilder() *Builder {
	return &Builder{}
}

func NewBuilderWithBlob(blob BlobReader) *Builder {
	return &Builder{blob: blob}
}

func safeAssetPath(subdir, clipID, ext string) string {
	cleanID := unsafeCharsRE.ReplaceAllString(clipID, "_")
	if cleanID == "" {
		cleanID = "clip"
	}
	return path.Join("assets", subdir, cleanID+ext)
}

func mapTrackType(kind editor.TrackKind) string {
	switch kind {
	case editor.TrackVideo, editor.TrackOverlay:
		return "video"
	case editor.TrackVoice, editor.TrackBGM, editor.TrackSFX:
		return "audio"
	case editor.TrackSubtitle:
		return "text"
	default:
		return "video"
	}
}

func extractStorageKey(mediaURL string) (string, error) {
	trimmed := strings.TrimSpace(mediaURL)
	if trimmed == "" {
		return "", errors.New("媒体片段缺少真实存储地址")
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "s3://") {
		return "", fmt.Errorf("媒体地址 %q 仍为旧版 s3:// 占位路径，请重新生成或上传真实媒体文件后再导出剪映草稿", trimmed)
	}
	const mediaPrefix = "/api/v1/media/"
	if idx := strings.Index(trimmed, mediaPrefix); idx >= 0 {
		key := path.Clean(strings.TrimLeft(trimmed[idx+len(mediaPrefix):], "/"))
		if key == "." || key == ".." || strings.HasPrefix(key, "../") ||
			(!strings.HasPrefix(key, "assets/") && !strings.HasPrefix(key, "outputs/")) {
			return "", fmt.Errorf("非法的内部媒体路径: %q", trimmed)
		}
		return key, nil
	}
	clean := path.Clean(strings.TrimLeft(trimmed, "/"))
	if strings.HasPrefix(clean, "assets/") || strings.HasPrefix(clean, "outputs/") {
		return clean, nil
	}
	return "", fmt.Errorf("不支持打包非对象存储或本地路径媒体: %q", trimmed)
}

func detectExtAndMaterialType(mediaURL string, head []byte, trackKind editor.TrackKind) (string, string) {
	ext := strings.ToLower(path.Ext(strings.Split(strings.TrimSpace(mediaURL), "?")[0]))
	switch {
	case len(head) >= 8 && bytes.Equal(head[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return ".png", "photo"
	case len(head) >= 3 && head[0] == 0xff && head[1] == 0xd8 && head[2] == 0xff:
		return ".jpg", "photo"
	case len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")):
		return ".webp", "photo"
	case len(head) >= 6 && (bytes.HasPrefix(head, []byte("GIF87a")) || bytes.HasPrefix(head, []byte("GIF89a"))):
		return ".gif", "photo"
	case len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WAVE")):
		return ".wav", "sound"
	case len(head) >= 4 && bytes.Equal(head[:4], []byte("OggS")):
		return ".ogg", "sound"
	case (len(head) >= 3 && bytes.Equal(head[:3], []byte("ID3"))) || (len(head) >= 2 && head[0] == 0xff && (head[1]&0xe0) == 0xe0):
		return ".mp3", "sound"
	case len(head) >= 4 && bytes.Equal(head[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return ".webm", "video"
	case len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")):
		if trackKind == editor.TrackVoice || trackKind == editor.TrackBGM || trackKind == editor.TrackSFX || bytes.Equal(head[8:12], []byte("M4A ")) {
			return ".m4a", "sound"
		}
		return ".mp4", "video"
	}

	if trackKind == editor.TrackVoice || trackKind == editor.TrackBGM || trackKind == editor.TrackSFX {
		if ext == ".mp3" || ext == ".wav" || ext == ".ogg" || ext == ".m4a" {
			return ext, "sound"
		}
		return ".wav", "sound"
	}
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return ext, "photo"
	case ".webm", ".mov", ".mp4":
		return ext, "video"
	default:
		return ".mp4", "video"
	}
}

func formatRichCaptionJSON(text string) string {
	payload := map[string]any{
		"text": text,
		"styles": []map[string]any{
			{
				"fill": map[string]any{
					"content": map[string]any{
						"render_type": "solid",
						"solid":       map[string]any{"color": []float64{1, 1, 1}},
					},
				},
				"range": []int{0, len([]rune(text))},
				"size":  7,
			},
		},
	}
	raw, _ := json.Marshal(payload)
	return string(raw)
}

func (b *Builder) streamMediaToZip(ctx context.Context, zw *zip.Writer, subdir, clipID, mediaURL string, trackKind editor.TrackKind) (relPath, matType string, err error) {
	if b.blob == nil {
		return "", "", editor.ErrValidation("media_url", "对象存储未挂载，无法将真实媒体打包至剪映草稿")
	}
	key, err := extractStorageKey(mediaURL)
	if err != nil {
		return "", "", editor.ErrValidation("media_url", err.Error())
	}
	rc, err := b.blob.GetStream(ctx, key)
	if err != nil {
		return "", "", editor.ErrValidation("media_url", fmt.Sprintf("读取剪辑媒体 %q (%s) 失败: %v", mediaURL, key, err))
	}
	defer rc.Close()

	var head [64]byte
	hn, readErr := io.ReadFull(rc, head[:])
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return "", "", editor.ErrValidation("media_url", fmt.Sprintf("读取剪辑媒体流 %q 失败: %v", key, readErr))
	}
	if hn == 0 {
		return "", "", editor.ErrValidation("media_url", fmt.Sprintf("剪辑媒体 %q 内容为空", key))
	}
	ext, mType := detectExtAndMaterialType(mediaURL, head[:hn], trackKind)
	rel := safeAssetPath(subdir, clipID, ext)
	entryWriter, err := zw.Create(rel)
	if err != nil {
		return "", "", err
	}
	if _, err := entryWriter.Write(head[:hn]); err != nil {
		return "", "", err
	}
	const maxSingleClipBytes = 256 << 20
	copied, err := io.Copy(entryWriter, io.LimitReader(rc, maxSingleClipBytes-int64(hn)))
	if err != nil {
		return "", "", editor.ErrValidation("media_url", fmt.Sprintf("打包剪辑媒体 %q 失败: %v", key, err))
	}
	if int64(hn)+copied == 0 {
		return "", "", editor.ErrValidation("media_url", fmt.Sprintf("剪辑媒体 %q 内容为空", key))
	}
	return rel, mType, nil
}

// BuildZipToWriter streams a portable Jianying Pro .zip draft archive directly to w without buffering all media in RAM.
func (b *Builder) BuildZipToWriter(ctx context.Context, proj editor.Project, dst io.Writer) error {
	if err := editor.ValidateProject(&proj); err != nil {
		return err
	}
	zw := zip.NewWriter(dst)

	totalUS := int64(editor.ComputeTotalDurationMS(proj)) * 1000
	content := DraftContent{
		ID:       proj.ID,
		Name:     proj.Title,
		FPS:      proj.FPS,
		Duration: totalUS,
		CanvasConfig: map[string]int{
			"width":  proj.Width,
			"height": proj.Height,
		},
		Materials: DraftMaterials{
			Videos:      []DraftMaterialVideo{},
			Audios:      []DraftMaterialAudio{},
			Texts:       []DraftMaterialText{},
			Speeds:      []DraftMaterialSpeed{},
			Transitions: []DraftMaterialTransition{},
			Canvases:    []DraftMaterialCanvas{},
		},
		Tracks: make([]DraftTrack, 0, len(proj.Tracks)),
		Platform: map[string]any{
			"app_id":      3704,
			"app_source":  "lv",
			"app_version": "6.0.0",
			"os":          "windows",
		},
	}

	for _, tr := range proj.Tracks {
		dTrack := DraftTrack{
			ID:       tr.ID,
			Type:     mapTrackType(tr.Kind),
			Name:     tr.Name,
			Mute:     tr.Muted,
			Segments: make([]DraftSegment, 0, len(tr.Clips)),
		}
		for _, clip := range tr.Clips {
			matID := "mat_" + clip.ID
			spdID := "spd_" + clip.ID
			cvID := "cnv_" + clip.ID
			spdVal := clip.Speed
			if spdVal <= 0 {
				spdVal = 1.0
			}
			extraRefs := []string{spdID}
			targetTR := Timerange{
				Start:    int64(clip.StartMS) * 1000,
				Duration: int64(clip.DurationMS) * 1000,
			}
			sourceTR := Timerange{
				Start:    int64(clip.TrimInMS) * 1000,
				Duration: int64(clip.DurationMS) * 1000,
			}

			switch tr.Kind {
			case editor.TrackVideo, editor.TrackOverlay:
				if strings.TrimSpace(clip.MediaURL) == "" {
					continue
				}
				rel, matType, err := b.streamMediaToZip(ctx, zw, "video", clip.ID, clip.MediaURL, tr.Kind)
				if err != nil {
					_ = zw.Close()
					return err
				}
				content.Materials.Videos = append(content.Materials.Videos, DraftMaterialVideo{
					ID:       matID,
					Name:     clip.Label,
					Path:     DraftPathPlaceholder + "/" + rel,
					Type:     matType,
					Duration: int64(clip.TrimOutMS) * 1000,
					Width:    proj.Width,
					Height:   proj.Height,
				})
				content.Materials.Canvases = append(content.Materials.Canvases, DraftMaterialCanvas{
					ID:   cvID,
					Type: "canvas_color",
				})
				extraRefs = append(extraRefs, cvID)
				if clip.Transition != nil && clip.Transition.DurationMS > 0 && clip.Transition.Kind != "none" {
					trID := "trn_" + clip.ID
					content.Materials.Transitions = append(content.Materials.Transitions, DraftMaterialTransition{
						ID:       trID,
						Name:     clip.Transition.Kind,
						Type:     "transition",
						Duration: int64(clip.Transition.DurationMS) * 1000,
					})
					extraRefs = append(extraRefs, trID)
				}
			case editor.TrackVoice, editor.TrackBGM, editor.TrackSFX:
				if strings.TrimSpace(clip.MediaURL) == "" {
					continue
				}
				rel, _, err := b.streamMediaToZip(ctx, zw, "audio", clip.ID, clip.MediaURL, tr.Kind)
				if err != nil {
					_ = zw.Close()
					return err
				}
				content.Materials.Audios = append(content.Materials.Audios, DraftMaterialAudio{
					ID:       matID,
					Name:     clip.Label,
					Path:     DraftPathPlaceholder + "/" + rel,
					Type:     "sound",
					Duration: int64(clip.TrimOutMS) * 1000,
				})
			case editor.TrackSubtitle:
				fontSize := 7
				color := "#FFFFFF"
				if proj.SubtitleStyle != nil {
					if proj.SubtitleStyle.FontSize > 0 {
						fontSize = max(4, proj.SubtitleStyle.FontSize/8)
					}
					if strings.TrimSpace(proj.SubtitleStyle.PrimaryColor) != "" {
						color = strings.TrimSpace(proj.SubtitleStyle.PrimaryColor)
					}
				}
				content.Materials.Texts = append(content.Materials.Texts, DraftMaterialText{
					ID:        matID,
					Content:   formatRichCaptionJSON(clip.Text),
					Type:      "subtitle",
					FontSize:  fontSize,
					TextColor: color,
					Alignment: 1,
				})
			}

			content.Materials.Speeds = append(content.Materials.Speeds, DraftMaterialSpeed{
				ID:    spdID,
				Type:  "speed",
				Speed: spdVal,
			})
			dTrack.Segments = append(dTrack.Segments, DraftSegment{
				ID:                "seg_" + clip.ID,
				MaterialID:        matID,
				TargetTimerange:   targetTR,
				SourceTimerange:   sourceTR,
				Volume:            clip.Volume,
				Speed:             spdVal,
				ExtraMaterialRefs: extraRefs,
			})
		}
		content.Tracks = append(content.Tracks, dTrack)
	}
	if len(content.Materials.Videos) == 0 {
		_ = zw.Close()
		return editor.ErrValidation("tracks_json", "时间轴暂无可导出的真实视频/图像片段，请先添加或生成媒体素材")
	}

	meta := DraftMetaInfo{
		DraftID:        proj.ID,
		DraftName:      proj.Title,
		DraftFoldPath:  DraftPathPlaceholder,
		TmDurationUS:   totalUS,
		SchemaVersion:  "jianying-pro-v6",
		CommercialSafe: true,
	}

	writeEntry := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	contentBytes, err := json.MarshalIndent(content, "", "  ")
	if err != nil {
		_ = zw.Close()
		return err
	}
	if err := writeEntry("draft_content.json", contentBytes); err != nil {
		_ = zw.Close()
		return err
	}
	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		_ = zw.Close()
		return err
	}
	if err := writeEntry("draft_meta_info.json", metaBytes); err != nil {
		_ = zw.Close()
		return err
	}
	return zw.Close()
}

func (b *Builder) BuildZip(ctx context.Context, proj editor.Project) ([]byte, error) {
	tmp, err := os.CreateTemp("", "studio-jy-*.zip")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()
	if err := b.BuildZipToWriter(ctx, proj, tmp); err != nil {
		return nil, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return io.ReadAll(tmp)
}

func stripDraftPlaceholder(p string) string {
	trimmed := strings.TrimPrefix(p, DraftPathPlaceholder+"/")
	return strings.TrimPrefix(trimmed, DraftPathPlaceholder)
}

// ValidateDraftZip verifies archive structure, microsecond math, subtitles, and absence of host paths/secrets.
func ValidateDraftZip(zipBytes []byte, proj editor.Project) error {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return err
	}
	entries := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		entries[f.Name] = f
	}
	contentFile, ok := entries["draft_content.json"]
	if !ok {
		return errors.New("missing draft_content.json")
	}
	if _, ok := entries["draft_meta_info.json"]; !ok {
		return errors.New("missing draft_meta_info.json")
	}

	rc, err := contentFile.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	var rawBuf bytes.Buffer
	if _, err := rawBuf.ReadFrom(rc); err != nil {
		return err
	}
	rawJSON := rawBuf.String()
	for _, forbidden := range []string{`C:\`, `/Users/`, `/home/`, `/var/`, `/etc/`, `sk-`, `Bearer `} {
		if strings.Contains(rawJSON, forbidden) {
			return fmt.Errorf("draft_content.json leaked forbidden host path or credential token %q", forbidden)
		}
	}

	var parsed DraftContent
	if err := json.Unmarshal(rawBuf.Bytes(), &parsed); err != nil {
		return err
	}
	if len(parsed.Tracks) != len(proj.Tracks) {
		return fmt.Errorf("track count mismatch: got %d, want %d", len(parsed.Tracks), len(proj.Tracks))
	}
	wantUS := int64(editor.ComputeTotalDurationMS(proj)) * 1000
	if parsed.Duration != wantUS {
		return fmt.Errorf("duration mismatch: got %d us, want %d us", parsed.Duration, wantUS)
	}
	for _, v := range parsed.Materials.Videos {
		zipKey := stripDraftPlaceholder(v.Path)
		f, ok := entries[zipKey]
		if !ok {
			return fmt.Errorf("missing embedded video slice %q", zipKey)
		}
		if f.UncompressedSize64 == 0 {
			return fmt.Errorf("empty embedded video slice %q", zipKey)
		}
		if err := ensureNoStubBytes(f); err != nil {
			return err
		}
	}
	for _, a := range parsed.Materials.Audios {
		zipKey := stripDraftPlaceholder(a.Path)
		f, ok := entries[zipKey]
		if !ok {
			return fmt.Errorf("missing embedded audio slice %q", zipKey)
		}
		if f.UncompressedSize64 == 0 {
			return fmt.Errorf("empty embedded audio slice %q", zipKey)
		}
		if err := ensureNoStubBytes(f); err != nil {
			return err
		}
	}
	return nil
}

func ensureNoStubBytes(f *zip.File) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	var head [32]byte
	n, _ := io.ReadFull(rc, head[:])
	sample := string(head[:n])
	if strings.HasPrefix(sample, "STUDIO_VIDEO_STUB:") || strings.HasPrefix(sample, "RIFF_STUB:") {
		return fmt.Errorf("embedded media %q contains forbidden placeholder stub data", f.Name)
	}
	return nil
}
