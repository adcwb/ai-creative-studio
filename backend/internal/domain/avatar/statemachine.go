package avatar

import (
	"fmt"
	"sort"
	"strings"
)

func ValidateProfile(p *AvatarProfile) error {
	if p == nil {
		return ErrValidation("profile", "数字人档案不能为空")
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return ErrValidation("name", "数字人形象名称不能为空")
	}
	if strings.TrimSpace(p.VoiceID) == "" {
		return ErrValidation("voice_id", "必须绑定声音实验室音色 ID")
	}
	if strings.TrimSpace(p.PortraitImageURL) == "" && strings.TrimSpace(p.BaseVideoURL) == "" {
		return ErrValidation("portrait_image_url", "请提供正脸人像图或坐姿底板视频")
	}
	switch p.PreferredEngine {
	case EngineMuseTalk15, EngineEchoMimicV2, EngineFlashHeadRTC:
	default:
		p.PreferredEngine = EngineMuseTalk15
	}
	// Regulatory compliance: AI generated indicator watermark is mandatory and non-disableable.
	p.AIWatermarkRequired = true
	if strings.TrimSpace(p.Status) == "" {
		p.Status = "ready"
	}
	return nil
}

func ValidateJob(j *AvatarJob) error {
	if j == nil {
		return ErrValidation("job", "数字人合成任务不能为空")
	}
	if strings.TrimSpace(j.AvatarProfileID) == "" {
		return ErrValidation("avatar_profile_id", "必须选择数字人档案")
	}
	if strings.TrimSpace(j.ScriptText) == "" {
		return ErrValidation("script_text", "播报口播稿不能为空")
	}
	switch j.EngineMode {
	case EngineMuseTalk15, EngineEchoMimicV2, EngineFlashHeadRTC:
	default:
		j.EngineMode = EngineMuseTalk15
	}
	if strings.TrimSpace(j.Resolution) == "" {
		j.Resolution = "1080p"
	}
	if j.FPS <= 0 {
		j.FPS = 25
	}
	j.AIWatermarkApplied = true
	if strings.TrimSpace(j.Status) == "" {
		j.Status = "queued"
	}
	return nil
}

// TransitionLiveState enforces legal live director state transitions including human mic takeover.
func TransitionLiveState(s *LiveSession, target LiveState) error {
	if s == nil {
		return ErrValidation("session", "直播场次不能为空")
	}
	if s.State == LiveStopped && target != LiveScriptCruise && target != LiveIdle {
		return ErrConflict("已结束场次不能直接切换至插播或接管状态")
	}
	switch target {
	case LiveIdle, LiveScriptCruise, LiveDanmakuInterject, LiveHumanTakeover, LiveStopped:
	default:
		return ErrValidation("state", fmt.Sprintf("非法的直播状态: %s", target))
	}
	s.State = target
	s.HumanTakeoverActive = target == LiveHumanTakeover
	s.AIWatermarkApplied = true
	return nil
}

// EnqueueDanmaku adds a danmaku interjection sorted by descending priority, avoiding mutation while stopped.
func EnqueueDanmaku(s *LiveSession, item DanmakuItem) error {
	if s == nil {
		return ErrValidation("session", "直播场次不能为空")
	}
	if s.State == LiveStopped {
		return ErrConflict("直播场次已停止，无法推入弹幕插播队列")
	}
	item.Content = strings.TrimSpace(item.Content)
	if item.Content == "" {
		return ErrValidation("content", "弹幕内容不能为空")
	}
	if strings.TrimSpace(item.Author) == "" {
		item.Author = "观众"
	}
	s.DanmakuQueue = append(s.DanmakuQueue, item)
	sort.SliceStable(s.DanmakuQueue, func(i, j int) bool {
		return s.DanmakuQueue[i].Priority > s.DanmakuQueue[j].Priority
	})
	if s.State == LiveScriptCruise {
		s.State = LiveDanmakuInterject
	}
	return nil
}
