package drama

import (
	"fmt"
	"sort"
	"strings"
)

// SplitScriptParagraphs segments raw script text into traceable paragraphs with optional speaker prefixes.
func SplitScriptParagraphs(script string) []ScriptParagraph {
	normalized := strings.ReplaceAll(script, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	out := make([]ScriptParagraph, 0, len(lines))
	idx := 0
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		idx++
		speaker := ""
		body := trimmed
		for _, sep := range []string{"：", ":"} {
			if pos := strings.Index(trimmed, sep); pos > 0 && pos < 24 {
				speaker = strings.TrimSpace(trimmed[:pos])
				body = strings.TrimSpace(trimmed[pos+len(sep):])
				break
			}
		}
		out = append(out, ScriptParagraph{
			ID:      fmt.Sprintf("para_%d", idx),
			Index:   idx,
			Speaker: speaker,
			Text:    body,
		})
	}
	return out
}

func ValidateAsset(asset *BibleAsset) error {
	if asset == nil {
		return ErrValidation("asset", "资产不能为空")
	}
	asset.Name = strings.TrimSpace(asset.Name)
	if asset.Name == "" {
		return ErrValidation("name", "设定资产名称不能为空")
	}
	switch asset.Kind {
	case AssetCharacter, AssetScene, AssetProp:
	default:
		return ErrValidation("kind", "资产类型必须为 character、scene 或 prop")
	}
	if asset.LockedVer <= 0 {
		asset.LockedVer = 1
	}
	if asset.RefImageURLs == nil {
		asset.RefImageURLs = []string{}
	}
	if asset.StyleTokens == nil {
		asset.StyleTokens = []string{}
	}
	return nil
}

func ValidateShot(shot *Shot) error {
	if shot == nil {
		return ErrValidation("shot", "分镜不能为空")
	}
	shot.Title = strings.TrimSpace(shot.Title)
	shot.TenElements.SubjectAction = strings.TrimSpace(shot.TenElements.SubjectAction)
	if shot.Title == "" && shot.TenElements.SubjectAction == "" {
		return ErrValidation("title", "分镜标题或主体动作描述不能为空")
	}
	if shot.Title == "" {
		shot.Title = shot.TenElements.SubjectAction
	}
	if shot.TenElements.DurationSec <= 0 {
		shot.TenElements.DurationSec = 4
	}
	if strings.TrimSpace(shot.TenElements.AspectRatio) == "" {
		shot.TenElements.AspectRatio = "16:9"
	}
	if shot.PinnedAssets == nil {
		shot.PinnedAssets = []AssetPinRef{}
	}
	if shot.Candidates == nil {
		shot.Candidates = []ShotCandidate{}
	}
	if strings.TrimSpace(shot.Status) == "" {
		shot.Status = "draft"
	}
	return nil
}

// CheckContinuity detects cross-shot broken links, stale asset lock versions, and missing voice bindings.
func CheckContinuity(ep Episode, assets []BibleAsset, shots []Shot) []ContinuityConflict {
	paraSet := make(map[string]struct{}, len(ep.Paragraphs))
	for _, p := range ep.Paragraphs {
		paraSet[p.ID] = struct{}{}
	}
	assetMap := make(map[string]BibleAsset, len(assets))
	for _, a := range assets {
		assetMap[a.ID] = a
	}

	conflicts := make([]ContinuityConflict, 0)
	for _, s := range shots {
		if pid := strings.TrimSpace(s.SourceParagraphID); pid != "" {
			if _, ok := paraSet[pid]; !ok {
				conflicts = append(conflicts, ContinuityConflict{
					ShotID:    s.ID,
					ShotTitle: s.Title,
					Code:      "orphan_paragraph",
					Message:   fmt.Sprintf("分镜引用的剧本段落 %s 不存在", pid),
				})
			}
		}

		hasDialogue := strings.TrimSpace(s.TenElements.Dialogue) != ""
		for _, pin := range s.PinnedAssets {
			asset, ok := assetMap[pin.AssetID]
			if !ok {
				conflicts = append(conflicts, ContinuityConflict{
					ShotID:    s.ID,
					ShotTitle: s.Title,
					AssetID:   pin.AssetID,
					Code:      "missing_asset",
					Message:   fmt.Sprintf("分镜锁定的设定资产 %s 已不存在", pin.AssetID),
				})
				continue
			}
			if pin.PinnedVersion != asset.LockedVer {
				conflicts = append(conflicts, ContinuityConflict{
					ShotID:    s.ID,
					ShotTitle: s.Title,
					AssetID:   asset.ID,
					Code:      "stale_asset_version",
					Message:   fmt.Sprintf("资产「%s」已更新至 v%d，当前分镜仍锁定 v%d", asset.Name, asset.LockedVer, pin.PinnedVersion),
				})
			}
			if hasDialogue && asset.Kind == AssetCharacter && strings.TrimSpace(asset.VoiceID) == "" && strings.TrimSpace(pin.VoiceID) == "" {
				conflicts = append(conflicts, ContinuityConflict{
					ShotID:    s.ID,
					ShotTitle: s.Title,
					AssetID:   asset.ID,
					Code:      "missing_character_voice",
					Message:   fmt.Sprintf("有对白分镜锁定了角色「%s」，但未绑定专属音色", asset.Name),
				})
			}
		}
	}
	return conflicts
}

// RepairContinuity auto-repairs broken paragraph anchors, stale locked asset versions,
// dangling asset pins, and missing character voice bindings for the episode or a targeted shot/asset.
func RepairContinuity(ep Episode, assets []BibleAsset, shots []Shot, shotIDFilter, assetIDFilter string) ([]Shot, int) {
	paraSet := make(map[string]struct{}, len(ep.Paragraphs))
	for _, p := range ep.Paragraphs {
		paraSet[p.ID] = struct{}{}
	}
	assetMap := make(map[string]BibleAsset, len(assets))
	for _, a := range assets {
		assetMap[a.ID] = a
	}

	shotFilter := strings.TrimSpace(shotIDFilter)
	assetFilter := strings.TrimSpace(assetIDFilter)
	modified := make([]Shot, 0)
	fixedCount := 0

	for _, s := range shots {
		if shotFilter != "" && s.ID != shotFilter {
			continue
		}
		changed := false

		if assetFilter == "" {
			if pid := strings.TrimSpace(s.SourceParagraphID); pid != "" {
				if _, ok := paraSet[pid]; !ok {
					if len(ep.Paragraphs) > 0 {
						idx := s.SequenceNo - 1
						if idx < 0 {
							idx = 0
						}
						s.SourceParagraphID = ep.Paragraphs[idx%len(ep.Paragraphs)].ID
					} else {
						s.SourceParagraphID = ""
					}
					changed = true
					fixedCount++
				}
			}
		}

		hasDialogue := strings.TrimSpace(s.TenElements.Dialogue) != ""
		nextPins := make([]AssetPinRef, 0, len(s.PinnedAssets))
		for _, pin := range s.PinnedAssets {
			asset, ok := assetMap[pin.AssetID]
			matchesAsset := assetFilter == "" || pin.AssetID == assetFilter
			if !ok {
				if matchesAsset {
					changed = true
					fixedCount++
					continue
				}
				nextPins = append(nextPins, pin)
				continue
			}

			if matchesAsset {
				if pin.PinnedVersion != asset.LockedVer {
					pin.PinnedVersion = asset.LockedVer
					pin.AssetKind = asset.Kind
					if strings.TrimSpace(asset.VoiceID) != "" {
						pin.VoiceID = strings.TrimSpace(asset.VoiceID)
					}
					changed = true
					fixedCount++
				}
				if hasDialogue && asset.Kind == AssetCharacter && strings.TrimSpace(asset.VoiceID) == "" && strings.TrimSpace(pin.VoiceID) == "" {
					pin.VoiceID = "voice_corp_narrator"
					changed = true
					fixedCount++
				}
			}
			nextPins = append(nextPins, pin)
		}

		if changed {
			s.PinnedAssets = nextPins
			modified = append(modified, s)
		}
	}

	return modified, fixedCount
}

// BuildPushClips transforms ordered shots into timeline-ready video, voice, and subtitle clips.
func BuildPushClips(shots []Shot, assets []BibleAsset) []PushTimelineClip {
	assetMap := make(map[string]BibleAsset, len(assets))
	for _, a := range assets {
		assetMap[a.ID] = a
	}
	ordered := make([]Shot, len(shots))
	copy(ordered, shots)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].SequenceNo != ordered[j].SequenceNo {
			return ordered[i].SequenceNo < ordered[j].SequenceNo
		}
		return ordered[i].ID < ordered[j].ID
	})

	clips := make([]PushTimelineClip, 0, len(ordered))
	for _, s := range ordered {
		selectedVideo := ""
		selectedImage := ""
		voiceAudioURL := ""
		voiceDurationMS := 0
		bestVideo := ""
		bestImage := ""
		for _, c := range s.Candidates {
			url := strings.TrimSpace(c.MediaURL)
			if url == "" || (c.Status != "" && c.Status != "succeeded") {
				continue
			}
			selected := (s.SelectedCandidateID != "" && c.ID == s.SelectedCandidateID) || c.Selected
			switch c.Kind {
			case "audio":
				voiceAudioURL = url
				if c.DurationMS > 0 {
					voiceDurationMS = c.DurationMS
				}
			case "image":
				bestImage = url
				if selected {
					selectedImage = url
				}
			default:
				bestVideo = url
				if selected {
					selectedVideo = url
				}
			}
		}
		mediaURL := selectedVideo
		if mediaURL == "" {
			mediaURL = bestVideo
		}
		if mediaURL == "" {
			mediaURL = selectedImage
			if mediaURL == "" {
				mediaURL = bestImage
			}
		}
		voiceID := ""
		for _, pin := range s.PinnedAssets {
			if strings.TrimSpace(pin.VoiceID) != "" {
				voiceID = pin.VoiceID
				break
			}
			if a, ok := assetMap[pin.AssetID]; ok && a.Kind == AssetCharacter && strings.TrimSpace(a.VoiceID) != "" {
				voiceID = a.VoiceID
				break
			}
		}
		durMS := int(s.TenElements.DurationSec * 1000)
		if durMS <= 0 {
			durMS = 4000
		}
		if voiceDurationMS > 0 && voiceDurationMS+200 > durMS {
			durMS = voiceDurationMS + 200
		}
		ar := strings.TrimSpace(s.TenElements.AspectRatio)
		if ar == "" {
			ar = "16:9"
		}
		clips = append(clips, PushTimelineClip{
			ShotID:        s.ID,
			Title:         s.Title,
			MediaURL:      mediaURL,
			HasVideo:      bestVideo != "",
			DurationMS:    durMS,
			Dialogue:      strings.TrimSpace(s.TenElements.Dialogue),
			VoiceID:       voiceID,
			VoiceAudioURL: voiceAudioURL,
			AspectRatio:   ar,
			SequenceNo:    s.SequenceNo,
		})
	}
	return clips
}
