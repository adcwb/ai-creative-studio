package dramaapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/drama"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

const (
	PermissionWorkspaceRead  = "project:workspace:read"
	PermissionWorkspaceWrite = "project:workspace:write"
)

type Service struct {
	store  Store
	tasks  TaskDispatcher
	editor EditorPusher
	ids    IDGenerator
}

func NewService(store Store, tasks TaskDispatcher, editor EditorPusher, ids IDGenerator) *Service {
	return &Service{store: store, tasks: tasks, editor: editor, ids: ids}
}

func requireRead(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !iam.HasPermission(actor.Access, PermissionWorkspaceRead) && !iam.HasPermission(actor.Access, PermissionWorkspaceWrite) {
		return iam.NewError(403, "permission_denied", "缺少漫剧工坊读取权限")
	}
	return nil
}

func requireWrite(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !iam.HasPermission(actor.Access, PermissionWorkspaceWrite) {
		return iam.NewError(403, "permission_denied", "缺少漫剧工坊编辑权限")
	}
	return nil
}

func checkSeriesScope(actor iam.SubjectContext, ser *drama.Series) error {
	if actor.Access.IsSuperAdmin {
		return nil
	}
	target := iam.ResourceAccessTarget{
		OwnerUserID: ser.OwnerUserID,
		OwnerDeptID: ser.DeptID,
	}
	if !iam.CanAccessData(actor, target) {
		return iam.NewError(403, "permission_denied", "当前角色无权跨部门访问该漫剧系列")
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

func (s *Service) ListSeries(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]drama.Series, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if strings.TrimSpace(workspaceID) == "" {
		workspaceID = "ws_default"
	}
	items, err := s.store.ListSeries(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	visible := make([]drama.Series, 0, len(items))
	for _, ser := range items {
		if err := checkSeriesScope(actor, &ser); err == nil {
			visible = append(visible, ser)
		}
	}
	return visible, nil
}

func (s *Service) CreateSeries(ctx context.Context, actor iam.SubjectContext, in CreateSeriesInput) (*drama.Series, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, drama.ErrValidation("title", "漫剧系列标题不能为空")
	}
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	id, err := s.newID("ser")
	if err != nil {
		return nil, err
	}
	deptID := actor.PrimaryDeptID
	if deptID == "" {
		deptID = iam.PendingDepartmentID
	}
	now := time.Now().UTC()
	return s.store.CreateSeries(ctx, drama.Series{
		ID:           id,
		WorkspaceID:  wsID,
		OwnerUserID:  actor.UserID,
		DeptID:       deptID,
		Title:        strings.TrimSpace(in.Title),
		WorldSetting: strings.TrimSpace(in.WorldSetting),
		StyleGuide:   strings.TrimSpace(in.StyleGuide),
		CreatedAt:    now,
		UpdatedAt:    now,
	})
}

func (s *Service) GetSeriesDetail(ctx context.Context, actor iam.SubjectContext, seriesID string) (*SeriesDetail, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	ser, err := s.store.GetSeries(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	assets, err := s.store.ListAssets(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	eps, err := s.store.ListEpisodes(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	if assets == nil {
		assets = []drama.BibleAsset{}
	}
	if eps == nil {
		eps = []drama.Episode{}
	}
	return &SeriesDetail{Series: *ser, Assets: assets, Episodes: eps}, nil
}

func (s *Service) UpsertAsset(ctx context.Context, actor iam.SubjectContext, seriesID string, in UpsertAssetInput) (*drama.BibleAsset, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	ser, err := s.store.GetSeries(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	id := strings.TrimSpace(in.ID)
	version := 1
	createdAt := now
	if id != "" {
		if prev, err := s.store.GetAsset(ctx, seriesID, id); err == nil && prev != nil {
			version = prev.LockedVer + 1
			createdAt = prev.CreatedAt
		}
	} else {
		var err error
		id, err = s.newID("asset")
		if err != nil {
			return nil, err
		}
	}

	asset := drama.BibleAsset{
		ID:           id,
		SeriesID:     seriesID,
		Kind:         in.Kind,
		Name:         in.Name,
		Description:  strings.TrimSpace(in.Description),
		LockedVer:    version,
		RefImageURLs: in.RefImageURLs,
		VoiceID:      strings.TrimSpace(in.VoiceID),
		StyleTokens:  in.StyleTokens,
		CreatedAt:    createdAt,
		UpdatedAt:    now,
	}
	if err := drama.ValidateAsset(&asset); err != nil {
		return nil, err
	}
	return s.store.UpsertAsset(ctx, asset)
}

func (s *Service) CreateEpisode(ctx context.Context, actor iam.SubjectContext, seriesID string, in CreateEpisodeInput) (*drama.Episode, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	ser, err := s.store.GetSeries(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, drama.ErrValidation("title", "剧集标题不能为空")
	}
	id, err := s.newID("ep")
	if err != nil {
		return nil, err
	}
	epNo := in.EpisodeNumber
	if epNo <= 0 {
		epNo = 1
	}
	now := time.Now().UTC()
	return s.store.CreateEpisode(ctx, drama.Episode{
		ID:            id,
		SeriesID:      seriesID,
		EpisodeNumber: epNo,
		Title:         strings.TrimSpace(in.Title),
		ScriptText:    in.ScriptText,
		Paragraphs:    drama.SplitScriptParagraphs(in.ScriptText),
		CreatedAt:     now,
		UpdatedAt:     now,
	})
}

func (s *Service) ListShots(ctx context.Context, actor iam.SubjectContext, episodeID string) ([]drama.Shot, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	ep, err := s.store.GetEpisode(ctx, episodeID)
	if err != nil {
		return nil, err
	}
	ser, err := s.store.GetSeries(ctx, ep.SeriesID)
	if err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	shots, err := s.store.ListShots(ctx, episodeID)
	if err != nil {
		return nil, err
	}
	if shots == nil {
		return []drama.Shot{}, nil
	}
	return shots, nil
}

func (s *Service) UpsertShot(ctx context.Context, actor iam.SubjectContext, episodeID string, in UpsertShotInput) (*drama.Shot, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	ep, err := s.store.GetEpisode(ctx, episodeID)
	if err != nil {
		return nil, err
	}
	ser, err := s.store.GetSeries(ctx, ep.SeriesID)
	if err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	id := strings.TrimSpace(in.ID)
	createdAt := now
	seq := in.SequenceNo
	if id != "" {
		if prev, err := s.store.GetShot(ctx, episodeID, id); err == nil && prev != nil {
			createdAt = prev.CreatedAt
			if seq <= 0 {
				seq = prev.SequenceNo
			}
		}
	} else {
		id, err = s.newID("shot")
		if err != nil {
			return nil, err
		}
	}
	if seq <= 0 {
		existing, _ := s.store.ListShots(ctx, ep.ID)
		seq = len(existing) + 1
	}

	shot := drama.Shot{
		ID:                  id,
		EpisodeID:           episodeID,
		SequenceNo:          seq,
		SourceParagraphID:   strings.TrimSpace(in.SourceParagraphID),
		Title:               in.Title,
		TenElements:         in.TenElements,
		PinnedAssets:        in.PinnedAssets,
		Candidates:          in.Candidates,
		SelectedCandidateID: strings.TrimSpace(in.SelectedCandidateID),
		Status:              in.Status,
		CreatedAt:           createdAt,
		UpdatedAt:           now,
	}
	if err := drama.ValidateShot(&shot); err != nil {
		return nil, err
	}
	return s.store.UpsertShot(ctx, shot)
}

func (s *Service) CheckEpisodeContinuity(ctx context.Context, actor iam.SubjectContext, episodeID string) ([]drama.ContinuityConflict, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	ep, err := s.store.GetEpisode(ctx, episodeID)
	if err != nil {
		return nil, err
	}
	ser, err := s.store.GetSeries(ctx, ep.SeriesID)
	if err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	assets, err := s.store.ListAssets(ctx, ep.SeriesID)
	if err != nil {
		return nil, err
	}
	shots, err := s.store.ListShots(ctx, ep.ID)
	if err != nil {
		return nil, err
	}
	return drama.CheckContinuity(*ep, assets, shots), nil
}

func (s *Service) GenerateShotCandidate(ctx context.Context, actor iam.SubjectContext, episodeID, shotID, slotCode string) (string, *drama.Shot, error) {
	if err := requireWrite(actor); err != nil {
		return "", nil, err
	}
	ep, err := s.store.GetEpisode(ctx, episodeID)
	if err != nil {
		return "", nil, err
	}
	ser, err := s.store.GetSeries(ctx, ep.SeriesID)
	if err != nil {
		return "", nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return "", nil, err
	}
	sh, err := s.store.GetShot(ctx, episodeID, shotID)
	if err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(slotCode) == "" {
		slotCode = "drama_shot_generate"
	}
	candID, err := s.newID("cand")
	if err != nil {
		return "", nil, err
	}
	taskID := "task_" + candID
	if s.tasks != nil {
		prompt := fmt.Sprintf("[%s] %s | %s | %s", sh.TenElements.ShotSize, sh.TenElements.SubjectAction, sh.TenElements.Lighting, sh.TenElements.Atmosphere)
		taskID, err = s.tasks.DispatchTask(ctx, actor, TaskDispatchRequest{
			IdempotencyKey:      "drama-shot-" + candID,
			WorkspaceID:         ser.WorkspaceID,
			SlotCode:            slotCode,
			Prompt:              prompt,
			AspectRatio:         sh.TenElements.AspectRatio,
			ReferenceImageCount: len(sh.PinnedAssets),
			Extra: map[string]any{
				"episode_id": episodeID,
				"shot_id":    shotID,
			},
		})
		if err != nil {
			return "", nil, err
		}
	}
	cand := drama.ShotCandidate{
		ID:       candID,
		TaskID:   taskID,
		SlotCode: slotCode,
		MediaURL: fmt.Sprintf("s3://studio/drama/%s/%s.mp4", shotID, candID),
		Selected: len(sh.Candidates) == 0,
	}
	sh.Candidates = append(sh.Candidates, cand)
	if sh.SelectedCandidateID == "" {
		sh.SelectedCandidateID = candID
	}
	sh.Status = "queued"
	sh.UpdatedAt = time.Now().UTC()
	updated, err := s.store.UpsertShot(ctx, *sh)
	if err != nil {
		return "", nil, err
	}
	return taskID, updated, nil
}

func (s *Service) PushEpisodeToEditor(ctx context.Context, actor iam.SubjectContext, episodeID string) (string, int, error) {
	if err := requireWrite(actor); err != nil {
		return "", 0, err
	}
	ep, err := s.store.GetEpisode(ctx, episodeID)
	if err != nil {
		return "", 0, err
	}
	ser, err := s.store.GetSeries(ctx, ep.SeriesID)
	if err != nil {
		return "", 0, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return "", 0, err
	}
	assets, err := s.store.ListAssets(ctx, ep.SeriesID)
	if err != nil {
		return "", 0, err
	}
	shots, err := s.store.ListShots(ctx, ep.ID)
	if err != nil {
		return "", 0, err
	}
	if conflicts := drama.CheckContinuity(*ep, assets, shots); len(conflicts) > 0 {
		return "", 0, drama.ErrConflict("continuity_conflict", conflicts[0].Message)
	}
	clips := drama.BuildPushClips(shots, assets)
	if len(clips) == 0 {
		return "", 0, drama.ErrValidation("shots", "当前分集暂无可推送的分镜镜头")
	}
	if s.editor == nil {
		return "", 0, drama.ErrValidation("editor", "剪辑台推送服务尚未就绪")
	}
	projID, err := s.editor.ImportDramaEpisode(ctx, actor, ser.WorkspaceID, fmt.Sprintf("%s · %s", ser.Title, ep.Title), clips)
	if err != nil {
		return "", 0, err
	}
	return projID, len(clips), nil
}
