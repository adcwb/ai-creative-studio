package editor

import (
	"fmt"
	"sort"
	"strings"
)

func DefaultDucking() DuckingConfig {
	return DuckingConfig{
		Enabled:   true,
		TargetDB:  -14,
		AttackMS:  120,
		ReleaseMS: 280,
	}
}

func ValidateProject(p *Project) error {
	if p == nil {
		return ErrValidation("project", "剪辑项目不能为空")
	}
	p.Title = strings.TrimSpace(p.Title)
	if p.Title == "" {
		return ErrValidation("title", "剪辑项目名称不能为空")
	}
	if p.FPS <= 0 {
		p.FPS = 25
	}
	if p.Width <= 0 {
		p.Width = 1920
	}
	if p.Height <= 0 {
		p.Height = 1080
	}
	if p.Tracks == nil {
		p.Tracks = []TimelineTrack{}
	}
	for ti := range p.Tracks {
		tr := &p.Tracks[ti]
		switch tr.Kind {
		case TrackVideo, TrackOverlay, TrackVoice, TrackBGM, TrackSFX, TrackSubtitle:
		default:
			return ErrValidation("tracks_json", fmt.Sprintf("不支持的轨道类型: %s", tr.Kind))
		}
		if tr.Clips == nil {
			tr.Clips = []TimelineClip{}
		}
		for ci := range tr.Clips {
			clip := &tr.Clips[ci]
			if clip.StartMS < 0 {
				return ErrValidation("start_ms", "片段起始时间不能为负数")
			}
			if clip.DurationMS <= 0 {
				return ErrValidation("duration_ms", "片段时长必须大于 0 毫秒")
			}
			if clip.TrimInMS < 0 {
				return ErrValidation("trim_in_ms", "素材入点不能为负数")
			}
			if clip.TrimOutMS == 0 {
				clip.TrimOutMS = clip.TrimInMS + clip.DurationMS
			}
			if clip.TrimOutMS <= clip.TrimInMS {
				return ErrValidation("trim_out_ms", "素材出点必须大于入点")
			}
			if clip.Volume < 0 || clip.Volume > 2 {
				clip.Volume = 1
			}
			if clip.Speed < 0 || clip.Speed > 4 {
				return ErrValidation("speed", "片段倍速必须在 0.25x 至 4x 之间")
			}
			if clip.Speed > 0 && clip.Speed < 0.25 {
				clip.Speed = 0.25
			}
			if clip.Transition != nil && clip.Transition.DurationMS >= clip.DurationMS {
				return ErrValidation("transition", "转场重叠时长必须小于片段自身时长")
			}
		}
	}
	return nil
}

// ComputeTotalDurationMS returns total timeline span accounting for transition overlap windows.
func ComputeTotalDurationMS(p Project) int {
	maxEnd := 0
	for _, tr := range p.Tracks {
		for _, clip := range tr.Clips {
			end := clip.StartMS + clip.DurationMS
			if end > maxEnd {
				maxEnd = end
			}
		}
	}
	return maxEnd
}

// ComputeBgmDuckingWindows derives BGM attenuation windows whenever active voice clips play.
func ComputeBgmDuckingWindows(p Project) []DuckingWindow {
	if !p.Ducking.Enabled {
		return []DuckingWindow{}
	}
	var windows []DuckingWindow
	for _, tr := range p.Tracks {
		if tr.Kind != TrackVoice || tr.Muted {
			continue
		}
		for _, clip := range tr.Clips {
			hasKeys, audible := false, false
			for _, key := range clip.Keyframes {
				if key.Property == "volume" {
					hasKeys = true
					audible = audible || key.Value > 0
				}
			}
			if (hasKeys && !audible) || (!hasKeys && clip.Volume == 0) {
				continue
			}
			start := clip.StartMS - p.Ducking.AttackMS
			if start < 0 {
				start = 0
			}
			duration := clip.DurationMS
			if trimmed := clip.TrimOutMS - clip.TrimInMS; trimmed > 0 {
				duration = min(duration, trimmed)
			}
			end := clip.StartMS + duration + p.Ducking.ReleaseMS
			windows = append(windows, DuckingWindow{
				StartMS:  start,
				EndMS:    end,
				TargetDB: p.Ducking.TargetDB,
			})
		}
	}
	sort.Slice(windows, func(i, j int) bool {
		return windows[i].StartMS < windows[j].StartMS
	})
	return windows
}
