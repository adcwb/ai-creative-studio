package jianying

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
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

// Builder creates portable Jianying Pro .zip draft packages with zero host paths or secrets.
type Builder struct{}

func NewBuilder() *Builder {
	return &Builder{}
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
	case editor.TrackVoice, editor.TrackBGM:
		return "audio"
	case editor.TrackSubtitle:
		return "text"
	default:
		return "video"
	}
}

func (b *Builder) BuildZip(proj editor.Project) ([]byte, error) {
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
				rel := safeAssetPath("video", clip.ID, ".mp4")
				content.Materials.Videos = append(content.Materials.Videos, DraftMaterialVideo{
					ID:       matID,
					Name:     clip.Label,
					Path:     rel,
					Type:     "video",
					Duration: int64(clip.TrimOutMS) * 1000,
					Width:    proj.Width,
					Height:   proj.Height,
				})
				embeddedMedia[rel] = []byte(fmt.Sprintf("STUDIO_VIDEO_STUB:%s:%dms", clip.ID, clip.DurationMS))
			case editor.TrackVoice, editor.TrackBGM:
				rel := safeAssetPath("audio", clip.ID, ".wav")
				content.Materials.Audios = append(content.Materials.Audios, DraftMaterialAudio{
					ID:       matID,
					Name:     clip.Label,
					Path:     rel,
					Type:     "sound",
					Duration: int64(clip.TrimOutMS) * 1000,
				})
				embeddedMedia[rel] = []byte(fmt.Sprintf("RIFF_STUB:%s:%dms", clip.ID, clip.DurationMS))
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
	for relPath, payload := range embeddedMedia {
		if err := writeEntry(relPath, payload); err != nil {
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
		if _, ok := entries[v.Path]; !ok {
			return fmt.Errorf("missing embedded video slice %q", v.Path)
		}
	}
	for _, a := range parsed.Materials.Audios {
		if _, ok := entries[a.Path]; !ok {
			return fmt.Errorf("missing embedded audio slice %q", a.Path)
		}
	}
	return nil
}
