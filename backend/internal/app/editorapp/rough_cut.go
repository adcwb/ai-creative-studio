package editorapp

import (
	"context"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type RoughCutClip struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	StartMS    int    `json:"start_ms"`
	DurationMS int    `json:"duration_ms"`
	Dialogue   string `json:"dialogue,omitempty"`
}

type RoughCutChange struct {
	ClipID    string `json:"clip_id"`
	EndTrimMS int    `json:"end_trim_ms"`
	FadeMS    int    `json:"fade_ms"`
}

type RoughCutPlanner interface {
	PlanRoughCut(context.Context, iam.SubjectContext, string, []RoughCutClip) ([]RoughCutChange, error)
}

func (s *Service) SetRoughCutPlanner(planner RoughCutPlanner) { s.planner = planner }

func (s *Service) CreateRoughCut(ctx context.Context, actor iam.SubjectContext, id string) (*editor.Project, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	project, err := s.GetProject(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if s.planner == nil {
		return nil, iam.NewError(503, "provider_not_ready", "AI 剪辑模型未配置")
	}

	candidates := make([]RoughCutClip, 0)
	for _, track := range project.Tracks {
		if track.Kind != editor.TrackVideo || track.Muted {
			continue
		}
		for _, clip := range track.Clips {
			if clip.MediaURL == "" || strings.HasPrefix(clip.MediaURL, "s3://") {
				continue
			}
			candidate := RoughCutClip{ID: clip.ID, Label: clip.Label, StartMS: clip.StartMS, DurationMS: clip.DurationMS}
			for _, aux := range project.Tracks {
				if aux.Kind != editor.TrackSubtitle || aux.Muted {
					continue
				}
				for _, sub := range aux.Clips {
					if overlaps(clip.StartMS, clip.StartMS+clip.DurationMS, sub) {
						candidate.Dialogue += sub.Text + "\n"
					}
				}
			}
			candidates = append(candidates, candidate)
		}
	}
	if len(candidates) == 0 {
		return nil, editor.ErrValidation("tracks_json", "请先加入生成完成的视频或图像")
	}
	if len(candidates) > 100 {
		return nil, editor.ErrValidation("tracks_json", "单次 AI 粗剪最多支持 100 个画面片段")
	}
	changes, err := s.planner.PlanRoughCut(ctx, actor, project.WorkspaceID, candidates)
	if err != nil {
		return nil, err
	}
	if !applyRoughCut(project, changes) {
		return nil, editor.ErrValidation("tracks_json", "AI 未返回适用于当前素材的剪辑调整")
	}
	return s.CreateProject(ctx, actor, CreateProjectInput{
		WorkspaceID: project.WorkspaceID, Title: project.Title + " · AI 粗剪", FPS: project.FPS,
		Width: project.Width, Height: project.Height, Tracks: project.Tracks, Ducking: &project.Ducking,
	})
}

func overlaps(start, end int, c editor.TimelineClip) bool {
	return start < c.StartMS+c.DurationMS && end > c.StartMS
}

func applyRoughCut(p *editor.Project, changes []RoughCutChange) bool {
	byID := make(map[string]RoughCutChange, len(changes))
	for _, change := range changes {
		byID[change.ClipID] = change
	}
	type span struct{ end, length int }
	var cuts []span
	adjusted := false
	for ti := range p.Tracks {
		track := &p.Tracks[ti]
		if track.Muted || track.Kind != editor.TrackVideo {
			continue
		}
		for ci := range track.Clips {
			clip := &track.Clips[ci]
			change, ok := byID[clip.ID]
			if !ok || clip.MediaURL == "" || strings.HasPrefix(clip.MediaURL, "s3://") {
				continue
			}
			trim := min(change.EndTrimMS, 1000, clip.DurationMS/4, clip.TrimOutMS-clip.TrimInMS-1)
			end := clip.StartMS + clip.DurationMS
			if trim > 0 && len(clip.Keyframes) == 0 && (clip.Transition == nil || clip.Transition.DurationMS < clip.DurationMS-trim) {
				for oi, other := range p.Tracks {
					for oj, otherClip := range other.Clips {
						if (oi != ti || oj != ci) && overlaps(end-trim, end, otherClip) {
							trim = 0
							break
						}
					}
				}
				if trim > 0 {
					clip.DurationMS -= trim
					clip.TrimOutMS -= trim
					cuts = append(cuts, span{end: end, length: trim})
					adjusted = true
				}
			}
			if fade := min(change.FadeMS, 600, clip.DurationMS/4); fade >= 80 {
				clip.Transition = &editor.TransitionSpec{Kind: "fade_black", DurationMS: fade}
				adjusted = true
			}
		}
	}
	for ti := range p.Tracks {
		for ci := range p.Tracks[ti].Clips {
			clip := &p.Tracks[ti].Clips[ci]
			shift := 0
			for _, cut := range cuts {
				if clip.StartMS >= cut.end {
					shift += cut.length
				}
			}
			clip.StartMS -= shift
		}
	}
	return adjusted
}
