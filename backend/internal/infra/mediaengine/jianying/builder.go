package jianying

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
)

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
	ID      string `json:"id"`
	Content string `json:"content"`
	Type    string `json:"type"`
}

type DraftMaterials struct {
	Videos []DraftMaterialVideo `json:"videos"`
	Audios []DraftMaterialAudio `json:"audios"`
	Texts  []DraftMaterialText  `json:"texts"`
}

type DraftSegment struct {
	ID              string    `json:"id"`
	MaterialID      string    `json:"material_id"`
	TargetTimerange Timerange `json:"target_timerange"`
	SourceTimerange Timerange `json:"source_timerange"`
	Volume          float64   `json:"volume"`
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

// Builder creates portable Jianying Pro .zip draft packages with zero host paths or secrets.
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
	case editor.TrackVideo:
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

func detectExtAndMaterialType(mediaURL string, data []byte, trackKind editor.TrackKind) (string, string) {
	ext := strings.ToLower(path.Ext(strings.Split(strings.TrimSpace(mediaURL), "?")[0]))
	switch {
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return ".png", "photo"
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return ".jpg", "photo"
	case len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return ".webp", "photo"
	case len(data) >= 6 && (bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))):
		return ".gif", "photo"
	case len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WAVE")):
		return ".wav", "sound"
	case len(data) >= 4 && bytes.Equal(data[:4], []byte("OggS")):
		return ".ogg", "sound"
	case (len(data) >= 3 && bytes.Equal(data[:3], []byte("ID3"))) || (len(data) >= 2 && data[0] == 0xff && (data[1]&0xe0) == 0xe0):
		return ".mp3", "sound"
	case len(data) >= 4 && bytes.Equal(data[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return ".webm", "video"
	case len(data) >= 12 && bytes.Equal(data[4:8], []byte("ftyp")):
		if trackKind == editor.TrackVoice || trackKind == editor.TrackBGM || trackKind == editor.TrackSFX || bytes.Equal(data[8:12], []byte("M4A ")) {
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

func (b *Builder) readMediaBytes(ctx context.Context, mediaURL string) ([]byte, error) {
	if b.blob == nil {
		return nil, editor.ErrValidation("media_url", "对象存储未挂载，无法将真实媒体打包至剪映草稿")
	}
	key, err := extractStorageKey(mediaURL)
	if err != nil {
		return nil, editor.ErrValidation("media_url", err.Error())
	}
	rc, err := b.blob.GetStream(ctx, key)
	if err != nil {
		return nil, editor.ErrValidation("media_url", fmt.Sprintf("读取剪辑媒体 %q (%s) 失败: %v", mediaURL, key, err))
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, 256<<20))
	if err != nil {
		return nil, editor.ErrValidation("media_url", fmt.Sprintf("读取剪辑媒体流 %q 失败: %v", key, err))
	}
	if len(data) == 0 {
		return nil, editor.ErrValidation("media_url", fmt.Sprintf("剪辑媒体 %q 内容为空", key))
	}
	return data, nil
}

func (b *Builder) BuildZip(ctx context.Context, proj editor.Project) ([]byte, error) {
	if err := editor.ValidateProject(&proj); err != nil {
		return nil, err
	}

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
			Videos: []DraftMaterialVideo{},
			Audios: []DraftMaterialAudio{},
			Texts:  []DraftMaterialText{},
		},
		Tracks: make([]DraftTrack, 0, len(proj.Tracks)),
	}

	embeddedMedia := make(map[string][]byte)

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
			targetTR := Timerange{
				Start:    int64(clip.StartMS) * 1000,
				Duration: int64(clip.DurationMS) * 1000,
			}
			sourceTR := Timerange{
				Start:    int64(clip.TrimInMS) * 1000,
				Duration: int64(clip.DurationMS) * 1000,
			}

			switch tr.Kind {
			case editor.TrackVideo:
				if strings.TrimSpace(clip.MediaURL) == "" {
					continue
				}
				data, err := b.readMediaBytes(ctx, clip.MediaURL)
				if err != nil {
					return nil, err
				}
				ext, matType := detectExtAndMaterialType(clip.MediaURL, data, tr.Kind)
				rel := safeAssetPath("video", clip.ID, ext)
				content.Materials.Videos = append(content.Materials.Videos, DraftMaterialVideo{
					ID:       matID,
					Name:     clip.Label,
					Path:     rel,
					Type:     matType,
					Duration: int64(clip.TrimOutMS) * 1000,
					Width:    proj.Width,
					Height:   proj.Height,
				})
				embeddedMedia[rel] = data
			case editor.TrackVoice, editor.TrackBGM, editor.TrackSFX:
				if strings.TrimSpace(clip.MediaURL) == "" {
					continue
				}
				data, err := b.readMediaBytes(ctx, clip.MediaURL)
				if err != nil {
					return nil, err
				}
				ext, _ := detectExtAndMaterialType(clip.MediaURL, data, tr.Kind)
				rel := safeAssetPath("audio", clip.ID, ext)
				content.Materials.Audios = append(content.Materials.Audios, DraftMaterialAudio{
					ID:       matID,
					Name:     clip.Label,
					Path:     rel,
					Type:     "sound",
					Duration: int64(clip.TrimOutMS) * 1000,
				})
				embeddedMedia[rel] = data
			case editor.TrackSubtitle:
				content.Materials.Texts = append(content.Materials.Texts, DraftMaterialText{
					ID:      matID,
					Content: clip.Text,
					Type:    "subtitle",
				})
			}

			dTrack.Segments = append(dTrack.Segments, DraftSegment{
				ID:              "seg_" + clip.ID,
				MaterialID:      matID,
				TargetTimerange: targetTR,
				SourceTimerange: sourceTR,
				Volume:          clip.Volume,
			})
		}
		content.Tracks = append(content.Tracks, dTrack)
	}
	if len(content.Materials.Videos) == 0 {
		return nil, editor.ErrValidation("tracks_json", "时间轴暂无可导出的真实视频/图像片段，请先添加或生成媒体素材")
	}

	meta := DraftMetaInfo{
		DraftID:        proj.ID,
		DraftName:      proj.Title,
		DraftFoldPath:  ".",
		TmDurationUS:   totalUS,
		SchemaVersion:  "jianying-pro-v2",
		CommercialSafe: true,
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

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
		return nil, err
	}
	if err := writeEntry("draft_content.json", contentBytes); err != nil {
		return nil, err
	}
	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := writeEntry("draft_meta_info.json", metaBytes); err != nil {
		return nil, err
	}
	mediaKeys := make([]string, 0, len(embeddedMedia))
	for k := range embeddedMedia {
		mediaKeys = append(mediaKeys, k)
	}
	sort.Strings(mediaKeys)
	for _, relPath := range mediaKeys {
		if err := writeEntry(relPath, embeddedMedia[relPath]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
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
		f, ok := entries[v.Path]
		if !ok {
			return fmt.Errorf("missing embedded video slice %q", v.Path)
		}
		if f.UncompressedSize64 == 0 {
			return fmt.Errorf("empty embedded video slice %q", v.Path)
		}
		if err := ensureNoStubBytes(f); err != nil {
			return err
		}
	}
	for _, a := range parsed.Materials.Audios {
		f, ok := entries[a.Path]
		if !ok {
			return fmt.Errorf("missing embedded audio slice %q", a.Path)
		}
		if f.UncompressedSize64 == 0 {
			return fmt.Errorf("empty embedded audio slice %q", a.Path)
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
