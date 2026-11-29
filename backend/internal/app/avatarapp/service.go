package avatarapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/avatar"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type Service struct {
	store Store
	tasks TaskDispatcher
	ids   IDGenerator
}

func NewService(store Store, tasks TaskDispatcher, ids IDGenerator) *Service {
	return &Service{store: store, tasks: tasks, ids: ids}
}

func requireAvatarAdmin(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !iam.CanAccessAvatar(actor.Access) {
		return iam.NewError(403, "avatar_admin_required", "数字人演播厅现阶段仅限系统管理员访问")
	}
	return nil
}

func (s *Service) newID(prefix string) (string, error) {
	if s.ids == nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano()), nil
	}
	tok, err := s.ids.NewToken()
	if err != nil {
		return "", err
	}
	if len(tok) > 12 {
		tok = tok[:12]
	}
	return prefix + "_" + tok, nil
}

func (s *Service) ListProfiles(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]avatar.AvatarProfile, error) {
	if err := requireAvatarAdmin(actor); err != nil {
		return nil, err
	}
	if strings.TrimSpace(workspaceID) == "" {
		workspaceID = "ws_default"
	}
	items, err := s.store.ListProfiles(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []avatar.AvatarProfile{}, nil
	}
	return items, nil
}

func (s *Service) CreateProfile(ctx context.Context, actor iam.SubjectContext, in CreateProfileInput) (*avatar.AvatarProfile, error) {
	if err := requireAvatarAdmin(actor); err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	id, err := s.newID("av")
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	prof := avatar.AvatarProfile{
		ID:                  id,
		WorkspaceID:         wsID,
		OwnerUserID:         actor.UserID,
		Name:                in.Name,
		PortraitImageURL:    strings.TrimSpace(in.PortraitImageURL),
		BaseVideoURL:        strings.TrimSpace(in.BaseVideoURL),
		VoiceID:             in.VoiceID,
		PreferredEngine:     in.PreferredEngine,
		AIWatermarkRequired: true,
		Status:              "ready",
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if err := avatar.ValidateProfile(&prof); err != nil {
		return nil, err
	}
	return s.store.CreateProfile(ctx, prof)
}

func (s *Service) ListJobs(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]avatar.AvatarJob, error) {
	if err := requireAvatarAdmin(actor); err != nil {
		return nil, err
	}
	if strings.TrimSpace(workspaceID) == "" {
		workspaceID = "ws_default"
	}
	items, err := s.store.ListJobs(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []avatar.AvatarJob{}, nil
	}
	return items, nil
}

func (s *Service) CreateScienceVideoJob(ctx context.Context, actor iam.SubjectContext, in CreateScienceJobInput) (*avatar.AvatarJob, error) {
	if err := requireAvatarAdmin(actor); err != nil {
		return nil, err
	}
	prof, err := s.store.GetProfile(ctx, in.AvatarProfileID)
	if err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = prof.WorkspaceID
	}
	id, err := s.newID("avj")
	if err != nil {
		return nil, err
	}
	engineMode := in.EngineMode
	if engineMode == "" {
		engineMode = prof.PreferredEngine
	}
	slotCode := "avatar_lipsync_musetalk"
	if engineMode == avatar.EngineEchoMimicV2 {
		slotCode = "avatar_portrait_echomimic"
	}

	taskID := "task_" + id
	if s.tasks != nil {
		taskID, err = s.tasks.DispatchTask(ctx, actor, TaskDispatchRequest{
			IdempotencyKey: "avatar-job-" + id,
			WorkspaceID:    wsID,
			SlotCode:       slotCode,
			Prompt:         in.ScriptText,
			Extra: map[string]any{
				"avatar_profile_id":    prof.ID,
				"engine_mode":          engineMode,
				"voice_id":             prof.VoiceID,
				"ai_watermark_applied": true,
			},
		})
		if err != nil {
			return nil, err
		}
	}

	now := time.Now().UTC()
	job := avatar.AvatarJob{
		ID:                 id,
		WorkspaceID:        wsID,
		OwnerUserID:        actor.UserID,
		AvatarProfileID:    prof.ID,
		EngineMode:         engineMode,
		ScriptText:         strings.TrimSpace(in.ScriptText),
		Resolution:         in.Resolution,
		FPS:                in.FPS,
		AIWatermarkApplied: true,
		TaskID:             taskID,
		OutputURL:          fmt.Sprintf("s3://studio/avatars/renders/%s.mp4", id),
		Status:             "queued",
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := avatar.ValidateJob(&job); err != nil {
		return nil, err
	}
	return s.store.CreateJob(ctx, job)
}

func (s *Service) NegotiateWebRTC(ctx context.Context, actor iam.SubjectContext, req avatar.WebRTCSignalRequest) (*avatar.WebRTCSignalResponse, error) {
	if err := requireAvatarAdmin(actor); err != nil {
		return nil, err
	}
	if _, err := s.store.GetProfile(ctx, req.AvatarProfileID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.SDPOffer) == "" {
		return nil, avatar.ErrValidation("sdp_offer", "WebRTC SDP Offer 不能为空")
	}
	sessID, err := s.newID("rtc")
	if err != nil {
		return nil, err
	}
	bargeFlag := "0"
	if req.BargeInEnabled {
		bargeFlag = "1"
	}
	return &avatar.WebRTCSignalResponse{
		SessionID:          sessID,
		Engine:             string(avatar.EngineFlashHeadRTC),
		VAD:                "silero_vad",
		SDPAnswer:          fmt.Sprintf("v=0\r\no=studio-flashhead 0 0 IN IP4 127.0.0.1\r\ns=%s\r\na=barge-in:%s\r\n", sessID, bargeFlag),
		BargeInEnabled:     req.BargeInEnabled,
		AIWatermarkApplied: true,
	}, nil
}

func (s *Service) ListLiveSessions(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]avatar.LiveSession, error) {
	if err := requireAvatarAdmin(actor); err != nil {
		return nil, err
	}
	if strings.TrimSpace(workspaceID) == "" {
		workspaceID = "ws_default"
	}
	items, err := s.store.ListLiveSessions(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []avatar.LiveSession{}, nil
	}
	return items, nil
}

func (s *Service) StartLiveSession(ctx context.Context, actor iam.SubjectContext, in StartLiveSessionInput) (*avatar.LiveSession, error) {
	if err := requireAvatarAdmin(actor); err != nil {
		return nil, err
	}
	prof, err := s.store.GetProfile(ctx, in.AvatarProfileID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, avatar.ErrValidation("title", "直播间名称不能为空")
	}
	outMode := in.OutputMode
	if outMode == "" {
		outMode = avatar.OutputOBSClean
	}
	if outMode == avatar.OutputRTMPPush && strings.TrimSpace(in.RTMPTargetURL) == "" {
		return nil, avatar.ErrValidation("rtmp_target_url", "RTMP 推流模式下必须填写目标推流地址")
	}
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = prof.WorkspaceID
	}
	id, err := s.newID("live")
	if err != nil {
		return nil, err
	}
	scripts := in.ScriptQueue
	if scripts == nil {
		scripts = []string{}
	}
	now := time.Now().UTC()
	sess := avatar.LiveSession{
		ID:                  id,
		WorkspaceID:         wsID,
		OwnerUserID:         actor.UserID,
		AvatarProfileID:     prof.ID,
		Title:               strings.TrimSpace(in.Title),
		OutputMode:          outMode,
		RTMPTargetURL:       strings.TrimSpace(in.RTMPTargetURL),
		State:               avatar.LiveScriptCruise,
		ScriptQueue:         scripts,
		DanmakuQueue:        []avatar.DanmakuItem{},
		HumanTakeoverActive: false,
		AIWatermarkApplied:  true,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	return s.store.CreateLiveSession(ctx, sess)
}

func (s *Service) EnqueueLiveDanmaku(ctx context.Context, actor iam.SubjectContext, sessionID string, in EnqueueDanmakuInput) (*avatar.LiveSession, error) {
	if err := requireAvatarAdmin(actor); err != nil {
		return nil, err
	}
	sess, err := s.store.GetLiveSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	itemID, err := s.newID("dm")
	if err != nil {
		return nil, err
	}
	if err := avatar.EnqueueDanmaku(sess, avatar.DanmakuItem{
		ID:       itemID,
		Author:   in.Author,
		Content:  in.Content,
		Priority: in.Priority,
	}); err != nil {
		return nil, err
	}
	sess.UpdatedAt = time.Now().UTC()
	return s.store.UpdateLiveSession(ctx, *sess)
}

func (s *Service) SwitchLiveState(ctx context.Context, actor iam.SubjectContext, sessionID string, target avatar.LiveState) (*avatar.LiveSession, error) {
	if err := requireAvatarAdmin(actor); err != nil {
		return nil, err
	}
	sess, err := s.store.GetLiveSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if err := avatar.TransitionLiveState(sess, target); err != nil {
		return nil, err
	}
	sess.UpdatedAt = time.Now().UTC()
	return s.store.UpdateLiveSession(ctx, *sess)
}
