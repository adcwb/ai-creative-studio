package dramaapp

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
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
	store      Store
	deletes    DeleteStore
	runs       GenerationRunStore
	tasks      TaskDispatcher
	taskReader TaskStatusReader
	editor     EditorPusher
	ids        IDGenerator
	scriptGen  ScriptGenerator
	wsChecker  WorkspaceAccessChecker
}

func NewService(store Store, tasks TaskDispatcher, editor EditorPusher, ids IDGenerator) *Service {
	svc := &Service{store: store, tasks: tasks, editor: editor, ids: ids}
	if ds, ok := store.(DeleteStore); ok {
		svc.deletes = ds
	}
	if rs, ok := store.(GenerationRunStore); ok {
		svc.runs = rs
	}
	return svc
}

// SetScriptGenerator injects an optional LLM screenplay & storyboard generator.
func (s *Service) SetScriptGenerator(gen ScriptGenerator) {
	s.scriptGen = gen
}

func (s *Service) SetWorkspaceChecker(checker WorkspaceAccessChecker) {
	s.wsChecker = checker
}

func (s *Service) SetTaskStatusReader(reader TaskStatusReader) {
	s.taskReader = reader
}

func (s *Service) checkWorkspaceAccess(ctx context.Context, actor iam.SubjectContext, workspaceID string) error {
	if s.wsChecker == nil || actor.Access.IsSuperAdmin {
		return nil
	}
	ws := strings.TrimSpace(workspaceID)
	if ws == "" {
		return nil
	}
	ok, err := s.wsChecker.CanAccessWorkspace(ctx, actor, ws)
	if err != nil {
		return err
	}
	if !ok {
		return iam.NewError(403, "permission_denied", "当前账号无权访问目标工作空间")
	}
	return nil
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
	if err := s.checkWorkspaceAccess(ctx, actor, workspaceID); err != nil {
		return nil, err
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
	if err := s.checkWorkspaceAccess(ctx, actor, wsID); err != nil {
		return nil, err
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

func (s *Service) UpdateSeries(ctx context.Context, actor iam.SubjectContext, seriesID string, in UpdateSeriesInput) (*drama.Series, error) {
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
	if in.Title != nil {
		trimmed := strings.TrimSpace(*in.Title)
		if trimmed == "" {
			return nil, drama.ErrValidation("title", "漫剧系列标题不能为空")
		}
		ser.Title = trimmed
	}
	if in.WorldSetting != nil {
		ser.WorldSetting = strings.TrimSpace(*in.WorldSetting)
	}
	if in.StyleGuide != nil {
		ser.StyleGuide = strings.TrimSpace(*in.StyleGuide)
	}
	ser.UpdatedAt = time.Now().UTC()
	return s.store.UpdateSeries(ctx, *ser)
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

func (s *Service) UpdateEpisode(ctx context.Context, actor iam.SubjectContext, episodeID string, in UpdateEpisodeInput) (*drama.Episode, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	updater, ok := s.store.(EpisodeUpdateStore)
	if !ok {
		return nil, iam.NewError(503, "storage_unavailable", "分集更新存储尚未就绪")
	}
	ep, err := s.store.GetEpisode(ctx, episodeID)
	if err != nil {
		return nil, err
	}
	ser, err := s.store.GetSeries(ctx, ep.SeriesID)
	if err != nil {
		return nil, err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	if in.Title != nil {
		trimmed := strings.TrimSpace(*in.Title)
		if trimmed == "" {
			return nil, drama.ErrValidation("title", "剧集标题不能为空")
		}
		ep.Title = trimmed
	}
	if in.EpisodeNumber != nil && *in.EpisodeNumber > 0 {
		ep.EpisodeNumber = *in.EpisodeNumber
	}
	if in.ScriptText != nil {
		ep.ScriptText = *in.ScriptText
		ep.Paragraphs = drama.SplitScriptParagraphs(*in.ScriptText)
	}
	ep.UpdatedAt = time.Now().UTC()
	return updater.UpdateEpisode(ctx, *ep)
}

func (s *Service) ReorderShots(ctx context.Context, actor iam.SubjectContext, episodeID string, in ReorderShotsInput) ([]drama.Shot, error) {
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
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	shots, err := s.store.ListShots(ctx, episodeID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]drama.Shot, len(shots))
	for _, sh := range shots {
		byID[sh.ID] = sh
	}
	seen := make(map[string]bool, len(shots))
	ordered := make([]drama.Shot, 0, len(shots))
	for _, id := range in.ShotIDs {
		trimmed := strings.TrimSpace(id)
		if sh, ok := byID[trimmed]; ok && !seen[trimmed] {
			ordered = append(ordered, sh)
			seen[trimmed] = true
		}
	}
	for _, sh := range shots {
		if !seen[sh.ID] {
			ordered = append(ordered, sh)
		}
	}
	now := time.Now().UTC()
	result := make([]drama.Shot, 0, len(ordered))
	for idx, sh := range ordered {
		sh.SequenceNo = idx + 1
		sh.UpdatedAt = now
		saved, err := s.store.UpsertShot(ctx, sh)
		if err != nil {
			return nil, err
		}
		result = append(result, *saved)
	}
	return result, nil
}

func (s *Service) BatchGenerateEpisode(ctx context.Context, actor iam.SubjectContext, episodeID string, in BatchGenerateInput) (*BatchGenerateResult, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "image"
	}
	if kind != "image" && kind != "video" && kind != "audio" {
		return nil, drama.ErrValidation("kind", "批量类型仅支持 image、video 或 audio")
	}
	ep, err := s.store.GetEpisode(ctx, episodeID)
	if err != nil {
		return nil, err
	}
	ser, err := s.store.GetSeries(ctx, ep.SeriesID)
	if err != nil {
		return nil, err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	shots, err := s.store.ListShots(ctx, episodeID)
	if err != nil {
		return nil, err
	}
	res := &BatchGenerateResult{TaskIDs: []string{}, Failed: []string{}}
	for _, sh := range shots {
		if kind == "audio" && strings.TrimSpace(sh.TenElements.Dialogue) == "" {
			res.Skipped++
			continue
		}
		hasReady := false
		for _, c := range sh.Candidates {
			if c.Kind == kind && c.Status == "succeeded" && strings.TrimSpace(c.MediaURL) != "" {
				hasReady = true
				break
			}
		}
		if hasReady {
			res.Skipped++
			continue
		}
		taskID, _, genErr := s.GenerateShotCandidate(ctx, actor, episodeID, sh.ID, in.SlotCode, kind)
		if genErr != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("%s: %s", sh.Title, genErr.Error()))
			continue
		}
		res.Submitted++
		res.TaskIDs = append(res.TaskIDs, taskID)
	}
	return res, nil
}

func deriveShotStatus(sh *drama.Shot) string {
	for _, c := range sh.Candidates {
		if c.ID == sh.SelectedCandidateID && c.Status == "succeeded" && strings.TrimSpace(c.MediaURL) != "" {
			return "ready"
		}
	}
	for _, c := range sh.Candidates {
		if c.Status == "succeeded" && strings.TrimSpace(c.MediaURL) != "" {
			return "ready"
		}
	}
	for _, c := range sh.Candidates {
		if c.Status == "running" {
			return "running"
		}
	}
	for _, c := range sh.Candidates {
		if c.Status == "queued" || c.Status == "" {
			return "queued"
		}
	}
	if len(sh.Candidates) > 0 {
		return "failed"
	}
	return "draft"
}

func (s *Service) reconcileShotCandidates(ctx context.Context, actor iam.SubjectContext, workspaceID string, sh *drama.Shot) bool {
	if s.taskReader == nil || sh == nil || len(sh.Candidates) == 0 {
		return false
	}
	changed := false
	for i := range sh.Candidates {
		c := &sh.Candidates[i]
		if c.TaskID == "" {
			continue
		}
		if c.Status == "succeeded" && strings.TrimSpace(c.MediaURL) != "" {
			if c.Kind == "video" && strings.TrimSpace(c.LastFrameURL) == "" && c.TaskID != "" {
				if snap, err := s.taskReader.GetTaskStatus(ctx, actor, workspaceID, c.TaskID); err == nil && snap != nil && strings.TrimSpace(snap.LastFrameURL) != "" {
					c.LastFrameURL = strings.TrimSpace(snap.LastFrameURL)
					changed = true
				}
			} else if c.Kind == "audio" && c.DurationMS <= 0 && c.TaskID != "" {
				if snap, err := s.taskReader.GetTaskStatus(ctx, actor, workspaceID, c.TaskID); err == nil && snap != nil && snap.DurationMS > 0 {
					c.DurationMS = snap.DurationMS
					changed = true
				}
			}
			continue
		}
		if c.Status == "failed" {
			continue
		}
		snap, err := s.taskReader.GetTaskStatus(ctx, actor, workspaceID, c.TaskID)
		if err != nil || snap == nil {
			continue
		}
		switch snap.Status {
		case "queued", "running", "leased":
			state := snap.Status
			if state == "leased" {
				state = "running"
			}
			if c.Status != state {
				c.Status = state
				changed = true
			}
		case "succeeded":
			if c.Status != "succeeded" || c.MediaURL != snap.MediaURL ||
				(strings.TrimSpace(snap.LastFrameURL) != "" && c.LastFrameURL != strings.TrimSpace(snap.LastFrameURL)) ||
				(snap.DurationMS > 0 && c.DurationMS != snap.DurationMS) {
				c.Status = "succeeded"
				c.MediaURL = snap.MediaURL
				if strings.TrimSpace(snap.LastFrameURL) != "" {
					c.LastFrameURL = strings.TrimSpace(snap.LastFrameURL)
				}
				if snap.DurationMS > 0 {
					c.DurationMS = snap.DurationMS
				}
				c.ModelCode = snap.ModelCode
				c.ErrorMessage = ""
				changed = true
			}
		case "failed", "cancelled":
			msg := strings.TrimSpace(snap.ErrorMessage)
			if msg == "" {
				msg = "任务执行失败"
			}
			if c.Status != "failed" || c.ErrorMessage != msg {
				c.Status = "failed"
				c.ErrorMessage = msg
				changed = true
			}
		}
	}
	nextStatus := deriveShotStatus(sh)
	if sh.Status != nextStatus {
		sh.Status = nextStatus
		changed = true
	}
	return changed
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
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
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
	for i := range shots {
		if s.reconcileShotCandidates(ctx, actor, ser.WorkspaceID, &shots[i]) {
			if candidateStore, ok := s.store.(ShotCandidateStore); ok {
				if updated, err := candidateStore.UpdateShotCandidates(ctx, shots[i], shots[i].UpdatedAt); err == nil {
					shots[i] = *updated
				}
			} else {
				shots[i].UpdatedAt = time.Now().UTC()
				if updated, err := s.store.UpsertShot(ctx, shots[i]); err == nil {
					shots[i] = *updated
				}
			}
		}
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
		maxSeq := 0
		for _, ex := range existing {
			if ex.SequenceNo > maxSeq {
				maxSeq = ex.SequenceNo
			}
		}
		seq = maxSeq + 1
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

// RepairEpisodeContinuity auto-repairs continuity conflicts for an episode (or a specific shot/asset)
// and returns the updated shots and remaining conflicts.
func (s *Service) RepairEpisodeContinuity(ctx context.Context, actor iam.SubjectContext, episodeID string, in RepairContinuityInput) (*RepairContinuityResult, error) {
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
	assets, err := s.store.ListAssets(ctx, ep.SeriesID)
	if err != nil {
		return nil, err
	}
	shots, err := s.store.ListShots(ctx, ep.ID)
	if err != nil {
		return nil, err
	}
	modified, fixedCount := drama.RepairContinuity(*ep, assets, shots, strings.TrimSpace(in.ShotID), strings.TrimSpace(in.AssetID))
	now := time.Now().UTC()
	for _, sh := range modified {
		sh.UpdatedAt = now
		if _, err := s.store.UpsertShot(ctx, sh); err != nil {
			return nil, err
		}
	}
	updatedShots, err := s.store.ListShots(ctx, ep.ID)
	if err != nil {
		return nil, err
	}
	if updatedShots == nil {
		updatedShots = []drama.Shot{}
	}
	remaining := drama.CheckContinuity(*ep, assets, updatedShots)
	if remaining == nil {
		remaining = []drama.ContinuityConflict{}
	}
	return &RepairContinuityResult{
		FixedCount:         fixedCount,
		Shots:              updatedShots,
		RemainingConflicts: remaining,
	}, nil
}

func pickShotAnchorVisualURL(sh drama.Shot) string {
	for i := len(sh.Candidates) - 1; i >= 0; i-- {
		c := sh.Candidates[i]
		if c.Kind == "video" && c.Status == "succeeded" && strings.TrimSpace(c.LastFrameURL) != "" {
			return strings.TrimSpace(c.LastFrameURL)
		}
	}
	for i := len(sh.Candidates) - 1; i >= 0; i-- {
		c := sh.Candidates[i]
		if c.Kind == "image" && c.Status == "succeeded" && c.ID == sh.SelectedCandidateID && strings.TrimSpace(c.MediaURL) != "" {
			return strings.TrimSpace(c.MediaURL)
		}
	}
	for i := len(sh.Candidates) - 1; i >= 0; i-- {
		c := sh.Candidates[i]
		if c.Kind == "image" && c.Status == "succeeded" && strings.TrimSpace(c.MediaURL) != "" {
			return strings.TrimSpace(c.MediaURL)
		}
	}
	return ""
}

func (s *Service) findCharacterSeriesFallbackRef(ctx context.Context, seriesID, charAssetID string) string {
	eps, err := s.store.ListEpisodes(ctx, seriesID)
	if err != nil || len(eps) == 0 {
		return ""
	}
	sort.Slice(eps, func(i, j int) bool {
		if eps[i].EpisodeNumber != eps[j].EpisodeNumber {
			return eps[i].EpisodeNumber < eps[j].EpisodeNumber
		}
		return eps[i].CreatedAt.Before(eps[j].CreatedAt)
	})
	for _, ep := range eps {
		shots, sErr := s.store.ListShots(ctx, ep.ID)
		if sErr != nil {
			continue
		}
		sort.Slice(shots, func(i, j int) bool {
			return shots[i].SequenceNo < shots[j].SequenceNo
		})
		for _, candShot := range shots {
			pinned := false
			for _, p := range candShot.PinnedAssets {
				if p.AssetID == charAssetID {
					pinned = true
					break
				}
			}
			if !pinned {
				continue
			}
			for i := len(candShot.Candidates) - 1; i >= 0; i-- {
				c := candShot.Candidates[i]
				if c.Kind == "image" && c.Status == "succeeded" && strings.TrimSpace(c.MediaURL) != "" {
					return strings.TrimSpace(c.MediaURL)
				}
			}
		}
	}
	return ""
}

func (s *Service) findPreviousContinuityAnchor(ctx context.Context, seriesID string, ep *drama.Episode, sh *drama.Shot) (visualRefURL, anchorTitle, anchorAction string, fromPrevEpisode bool) {
	if ep == nil || sh == nil {
		return "", "", "", false
	}
	if curShots, err := s.store.ListShots(ctx, ep.ID); err == nil {
		var prev *drama.Shot
		for i := range curShots {
			cs := curShots[i]
			if cs.ID == sh.ID || cs.SequenceNo >= sh.SequenceNo {
				continue
			}
			if prev == nil || cs.SequenceNo > prev.SequenceNo {
				cp := cs
				prev = &cp
			}
		}
		if prev != nil {
			return pickShotAnchorVisualURL(*prev), prev.Title, strings.TrimSpace(prev.TenElements.SubjectAction), false
		}
	}
	if ep.EpisodeNumber <= 1 {
		return "", "", "", false
	}
	eps, err := s.store.ListEpisodes(ctx, seriesID)
	if err != nil {
		return "", "", "", false
	}
	var prevEp *drama.Episode
	for i := range eps {
		if eps[i].ID == ep.ID || eps[i].EpisodeNumber >= ep.EpisodeNumber {
			continue
		}
		if prevEp == nil || eps[i].EpisodeNumber > prevEp.EpisodeNumber {
			cp := eps[i]
			prevEp = &cp
		}
	}
	if prevEp == nil {
		return "", "", "", false
	}
	prevShots, err := s.store.ListShots(ctx, prevEp.ID)
	if err != nil || len(prevShots) == 0 {
		return "", "", "", false
	}
	last := prevShots[0]
	for _, ps := range prevShots[1:] {
		if ps.SequenceNo >= last.SequenceNo {
			last = ps
		}
	}
	return pickShotAnchorVisualURL(last), last.Title, strings.TrimSpace(last.TenElements.SubjectAction), true
}

func (s *Service) GenerateShotCandidate(ctx context.Context, actor iam.SubjectContext, episodeID, shotID, slotCode, kind string) (string, *drama.Shot, error) {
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
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return "", nil, err
	}
	sh, err := s.store.GetShot(ctx, episodeID, shotID)
	if err != nil {
		return "", nil, err
	}
	normalizedKind := strings.ToLower(strings.TrimSpace(kind))
	if normalizedKind == "" {
		normalizedKind = "video"
	}
	expected := map[string]string{"image": "drama.shot_image", "video": "drama.shot_video", "audio": "audio.tts_clone"}[normalizedKind]
	if expected == "" || (strings.TrimSpace(slotCode) != "" && slotCode != expected) {
		return "", nil, drama.ErrValidation("kind", "请选择匹配的图像、视频或配音槽位")
	}
	slotCode = expected
	if normalizedKind == "audio" && strings.TrimSpace(sh.TenElements.Dialogue) == "" {
		return "", nil, drama.ErrValidation("dialogue", "该镜头没有对白或旁白")
	}
	candID, err := s.newID("cand")
	if err != nil {
		return "", nil, err
	}

	assets, err := s.store.ListAssets(ctx, ep.SeriesID)
	if err != nil {
		return "", nil, err
	}
	if conflicts := drama.CheckContinuity(*ep, assets, []drama.Shot{*sh}); len(conflicts) > 0 {
		return "", nil, drama.ErrConflict("continuity_conflict", conflicts[0].Message)
	}
	s.reconcileShotCandidates(ctx, actor, ser.WorkspaceID, sh)
	assetByID := make(map[string]drama.BibleAsset, len(assets))
	for _, a := range assets {
		assetByID[a.ID] = a
	}
	refURLs := make([]string, 0)
	refBindings := make([]map[string]any, 0)
	seenAssetIDs := make(map[string]bool, len(sh.PinnedAssets))
	seenRefURLs := make(map[string]bool)
	appendRef := func(raw, role, name string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed != "" && !seenRefURLs[trimmed] {
			seenRefURLs[trimmed] = true
			refURLs = append(refURLs, trimmed)
			refBindings = append(refBindings, map[string]any{
				"role": role,
				"name": strings.TrimSpace(name),
				"url":  trimmed,
			})
		}
	}
	for _, pin := range sh.PinnedAssets {
		if seenAssetIDs[pin.AssetID] {
			continue
		}
		seenAssetIDs[pin.AssetID] = true
		if a, ok := assetByID[pin.AssetID]; ok {
			if len(a.RefImageURLs) > 0 {
				for _, u := range a.RefImageURLs {
					appendRef(u, string(a.Kind), a.Name)
				}
			} else if normalizedKind == "image" && a.Kind == drama.AssetCharacter && len(refURLs) < 3 {
				if fallbackCharRef := s.findCharacterSeriesFallbackRef(ctx, ep.SeriesID, a.ID); fallbackCharRef != "" {
					appendRef(fallbackCharRef, string(a.Kind), a.Name)
				}
			}
		}
	}

	subjectRefURLs := append([]string(nil), refURLs...)
	subjectRefBindings := append([]map[string]any(nil), refBindings...)

	anchorRefURL, anchorTitle, anchorAction, anchorFromPrevEp := "", "", "", false
	if normalizedKind == "image" || normalizedKind == "video" {
		anchorRefURL, anchorTitle, anchorAction, anchorFromPrevEp = s.findPreviousContinuityAnchor(ctx, ep.SeriesID, ep, sh)
		if normalizedKind == "image" && anchorRefURL != "" && len(refURLs) < 3 {
			appendRef(anchorRefURL, "anchor", anchorTitle)
		}
	}

	taskID := "task_" + candID
	if s.tasks != nil {
		ten := sh.TenElements
		extra := map[string]any{
			"episode_id":   episodeID,
			"shot_id":      shotID,
			"candidate_id": candID,
			"kind":         normalizedKind,
		}
		aspect := sh.TenElements.AspectRatio
		seconds := 0
		var prompt string
		var hasVideoFirstFrame bool
		if normalizedKind == "video" {
			seconds = max(2, int(math.Ceil(ten.DurationSec)))
			extra["min_duration_seconds"] = seconds
			var fallbackImg string
			for _, cand := range sh.Candidates {
				if cand.Kind != "image" || cand.Status != "succeeded" || strings.TrimSpace(cand.MediaURL) == "" {
					continue
				}
				if cand.ID == sh.SelectedCandidateID {
					refURLs = []string{cand.MediaURL}
					extra["first_frame"] = true
					hasVideoFirstFrame = true
					break
				}
				fallbackImg = cand.MediaURL
			}
			if !hasVideoFirstFrame && fallbackImg != "" {
				refURLs = []string{fallbackImg}
				extra["first_frame"] = true
				hasVideoFirstFrame = true
			}
			if !hasVideoFirstFrame && anchorRefURL != "" {
				refURLs = []string{anchorRefURL}
				extra["first_frame"] = true
				hasVideoFirstFrame = true
			}
			if len(subjectRefURLs) > 0 {
				extra["subject_ref_urls"] = subjectRefURLs
			}
			if len(subjectRefBindings) > 0 {
				extra["reference_bindings"] = subjectRefBindings
			}
			// Auto-wire existing succeeded TTS audio for audio-driven lip-sync models.
			var drivingAudioURL string
			for i := len(sh.Candidates) - 1; i >= 0; i-- {
				c := sh.Candidates[i]
				if c.Kind == "audio" && c.Status == "succeeded" && strings.TrimSpace(c.MediaURL) != "" {
					drivingAudioURL = strings.TrimSpace(c.MediaURL)
					break
				}
			}
			if drivingAudioURL != "" {
				extra["driving_audio_url"] = drivingAudioURL
			} else if strings.TrimSpace(ten.SoundFX) != "" {
				extra["generate_audio"] = true
			}
			if hasVideoFirstFrame {
				h := fnv.New64a()
				_, _ = h.Write([]byte(ser.ID + ":" + sh.ID))
				extra["seed"] = int64(h.Sum64() & 0x7fffffff)
			}
		}
		if normalizedKind == "audio" {
			prompt, aspect, refURLs = strings.TrimSpace(ten.Dialogue), "", nil
			if voiceID := resolveShotVoiceID(ep, sh, assets); voiceID != "" {
				extra["voice_id"] = voiceID
			}
		} else if normalizedKind == "video" && hasVideoFirstFrame {
			// Subtraction I2V prompt: keep camera vector, single motion directive, and subtle atmosphere;
			// avoid repeating verbose world setting or static three-view descriptions that cause boiling.
			parts := make([]string, 0, 6)
			appendLabeled := func(label, val string) {
				if trimmed := strings.TrimSpace(val); trimmed != "" {
					parts = append(parts, label+"："+trimmed)
				}
			}
			appendLabeled("运镜", ten.CameraMovement)
			motionText := strings.TrimSpace(ten.MotionDirective)
			if motionText == "" {
				motionText = strings.TrimSpace(ten.SubjectAction)
			}
			appendLabeled("动态变化", motionText)
			appendLabeled("光影氛围", strings.Trim(strings.TrimSpace(ten.Lighting)+"，"+strings.TrimSpace(ten.Atmosphere), "，"))
			if anchorAction != "" {
				parts = append(parts, fmt.Sprintf("承接上一镜头结尾动作与氛围：%s", trimTitle(anchorAction, 80)))
			}
			if len(parts) == 0 {
				parts = append(parts, "画面自然流动，主体微动与光影延续")
			}
			prompt = strings.Join(parts, "；") + "。"
			extra["prompt_extend"] = false
		} else {
			parts := make([]string, 0, 12)
			appendLabeled := func(label, val string) {
				if trimmed := strings.TrimSpace(val); trimmed != "" {
					parts = append(parts, label+"："+trimmed)
				}
			}
			appendLabeled("世界观", ser.WorldSetting)
			appendLabeled("视觉风格", ser.StyleGuide)
			appendLabeled("景别", ten.ShotSize)
			appendLabeled("视角", ten.CameraAngle)
			if normalizedKind == "video" {
				appendLabeled("运镜", ten.CameraMovement)
			}
			visualAction := strings.TrimSpace(ten.SubjectAction)
			if normalizedKind == "image" && strings.TrimSpace(ten.StaticComposition) != "" {
				visualAction = strings.TrimSpace(ten.StaticComposition)
			} else if normalizedKind == "video" && strings.TrimSpace(ten.MotionDirective) != "" {
				visualAction = strings.TrimSpace(ten.MotionDirective)
			}
			appendLabeled("主体与构图", visualAction)
			appendLabeled("光影", ten.Lighting)
			appendLabeled("氛围", ten.Atmosphere)
			seenPromptAssets := make(map[string]bool, len(sh.PinnedAssets))
			for _, pin := range sh.PinnedAssets {
				if seenPromptAssets[pin.AssetID] {
					continue
				}
				seenPromptAssets[pin.AssetID] = true
				if a, ok := assetByID[pin.AssetID]; ok {
					if cleanDesc := sanitizeVisualAssetDesc(a.Description); cleanDesc != "" {
						parts = append(parts, fmt.Sprintf("%s（%s）", strings.TrimSpace(a.Name), cleanDesc))
					}
				}
			}
			if normalizedKind == "image" {
				if anchorAction != "" {
					labelPrefix := "承接上一镜头画面"
					if anchorFromPrevEp {
						labelPrefix = "承接上集结尾画面"
					}
					if strings.TrimSpace(anchorTitle) != "" {
						parts = append(parts, fmt.Sprintf("%s（%s：%s），保持人物五官、服饰与光影色调延续", labelPrefix, strings.TrimSpace(anchorTitle), trimTitle(anchorAction, 80)))
					} else {
						parts = append(parts, fmt.Sprintf("%s（%s），保持人物五官、服饰与光影色调延续", labelPrefix, trimTitle(anchorAction, 80)))
					}
				}
				parts = append(parts, "单帧电影画面，纯净构图，无文字、无水印、无三视图、无分格边框，画面中各角色外形服饰严格区分，禁止同一人物重复出现或分身")
				extra["negative_prompt"] = "文字水印, 字幕, 签名, 三视图拼图, 漫画分格边框, 多余手指, 肢体扭曲, 面部崩坏, 双头分身, 动态模糊, 低分辨率"
				extra["prompt_extend"] = false
				h := fnv.New64a()
				_, _ = h.Write([]byte(ser.ID + ":" + sh.ID))
				extra["seed"] = int64(h.Sum64() & 0x7fffffff)
				if len(refBindings) > 0 {
					extra["reference_bindings"] = refBindings
				}
			} else if normalizedKind == "video" && anchorAction != "" {
				parts = append(parts, fmt.Sprintf("承接上一镜头结尾动作与氛围：%s", trimTitle(anchorAction, 80)))
			}
			prompt = strings.Join(parts, "；") + "。"
		}
		if len(refURLs) > 0 {
			extra["reference_urls"] = refURLs
		}
		taskID, err = s.tasks.DispatchTask(ctx, actor, TaskDispatchRequest{
			IdempotencyKey:      "drama-shot-" + candID,
			WorkspaceID:         ser.WorkspaceID,
			SlotCode:            slotCode,
			Prompt:              prompt,
			AspectRatio:         aspect,
			DurationSeconds:     seconds,
			ReferenceImageCount: len(refURLs),
			Extra:               extra,
		})
		if err != nil {
			return "", nil, err
		}
	}
	now := time.Now().UTC()
	cand := drama.ShotCandidate{
		ID:        candID,
		TaskID:    taskID,
		SlotCode:  slotCode,
		Kind:      normalizedKind,
		Status:    "queued",
		MediaURL:  "",
		Selected:  false,
		CreatedAt: now,
	}
	if candidateStore, ok := s.store.(ShotCandidateStore); ok {
		updated, err := candidateStore.AppendShotCandidate(ctx, episodeID, shotID, cand)
		if err != nil {
			return "", nil, err
		}
		s.reconcileShotCandidates(ctx, actor, ser.WorkspaceID, updated)
		return taskID, updated, nil
	}
	sh.Candidates = append(sh.Candidates, cand)
	sh.Status = deriveShotStatus(sh)
	sh.UpdatedAt = now
	updated, err := s.store.UpsertShot(ctx, *sh)
	if err != nil {
		return "", nil, err
	}
	return taskID, updated, nil
}

func (s *Service) SelectShotCandidate(ctx context.Context, actor iam.SubjectContext, episodeID, shotID, candidateID string) (*drama.Shot, error) {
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
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	sh, err := s.store.GetShot(ctx, episodeID, shotID)
	if err != nil {
		return nil, err
	}
	_ = s.reconcileShotCandidates(ctx, actor, ser.WorkspaceID, sh)

	targetID := strings.TrimSpace(candidateID)
	foundIdx := -1
	for i, c := range sh.Candidates {
		if c.ID == targetID {
			foundIdx = i
			break
		}
	}
	if foundIdx < 0 {
		return nil, drama.ErrNotFound("分镜候选不存在")
	}
	cand := sh.Candidates[foundIdx]
	if cand.Kind == "audio" {
		return nil, drama.ErrValidation("candidate_id", "配音独立进入配音轨，请选择图像或视频候选")
	}
	if (cand.Status != "" && cand.Status != "succeeded") || strings.TrimSpace(cand.MediaURL) == "" {
		return nil, drama.ErrValidation("candidate_id", "该候选尚未生成真实产物，无法选用")
	}
	for i := range sh.Candidates {
		sh.Candidates[i].Selected = (i == foundIdx)
	}
	sh.SelectedCandidateID = cand.ID
	sh.Status = "ready"
	if candidateStore, ok := s.store.(ShotCandidateStore); ok {
		return candidateStore.UpdateShotCandidates(ctx, *sh, sh.UpdatedAt)
	}
	sh.UpdatedAt = time.Now().UTC()
	return s.store.UpsertShot(ctx, *sh)
}

func (s *Service) DeleteSeries(ctx context.Context, actor iam.SubjectContext, seriesID string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	if s.deletes == nil {
		return iam.NewError(503, "storage_unavailable", "漫剧删除服务尚未配置")
	}
	ser, err := s.store.GetSeries(ctx, seriesID)
	if err != nil {
		return err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return err
	}
	return s.deletes.DeleteSeries(ctx, seriesID)
}

func (s *Service) DeleteAsset(ctx context.Context, actor iam.SubjectContext, seriesID, assetID string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	if s.deletes == nil {
		return iam.NewError(503, "storage_unavailable", "漫剧删除服务尚未配置")
	}
	ser, err := s.store.GetSeries(ctx, seriesID)
	if err != nil {
		return err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return err
	}
	if _, err := s.store.GetAsset(ctx, seriesID, assetID); err != nil {
		return err
	}
	// Clean dangling asset pins across all episodes in the series before deleting the asset.
	if eps, err := s.store.ListEpisodes(ctx, seriesID); err == nil {
		now := time.Now().UTC()
		for _, ep := range eps {
			shots, err := s.store.ListShots(ctx, ep.ID)
			if err != nil {
				continue
			}
			for _, sh := range shots {
				nextPins := make([]drama.AssetPinRef, 0, len(sh.PinnedAssets))
				removed := false
				for _, pin := range sh.PinnedAssets {
					if pin.AssetID == assetID {
						removed = true
						continue
					}
					nextPins = append(nextPins, pin)
				}
				if removed {
					sh.PinnedAssets = nextPins
					sh.UpdatedAt = now
					_, _ = s.store.UpsertShot(ctx, sh)
				}
			}
		}
	}
	return s.deletes.DeleteAsset(ctx, seriesID, assetID)
}

func (s *Service) DeleteEpisode(ctx context.Context, actor iam.SubjectContext, episodeID string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	if s.deletes == nil {
		return iam.NewError(503, "storage_unavailable", "漫剧删除服务尚未配置")
	}
	ep, err := s.store.GetEpisode(ctx, episodeID)
	if err != nil {
		return err
	}
	ser, err := s.store.GetSeries(ctx, ep.SeriesID)
	if err != nil {
		return err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return err
	}
	return s.deletes.DeleteEpisode(ctx, episodeID)
}

func (s *Service) DeleteShot(ctx context.Context, actor iam.SubjectContext, episodeID, shotID string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	if s.deletes == nil {
		return iam.NewError(503, "storage_unavailable", "漫剧删除服务尚未配置")
	}
	ep, err := s.store.GetEpisode(ctx, episodeID)
	if err != nil {
		return err
	}
	ser, err := s.store.GetSeries(ctx, ep.SeriesID)
	if err != nil {
		return err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return err
	}
	if _, err := s.store.GetShot(ctx, episodeID, shotID); err != nil {
		return err
	}
	return s.deletes.DeleteShot(ctx, episodeID, shotID)
}

func (s *Service) PushEpisodeToEditor(ctx context.Context, actor iam.SubjectContext, episodeID string) (string, int, error) {
	return s.PushEpisodeToEditorProject(ctx, actor, episodeID, "")
}

func (s *Service) PushEpisodeToEditorProject(ctx context.Context, actor iam.SubjectContext, episodeID, projectID string) (string, int, error) {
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
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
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
	for i := range shots {
		s.reconcileShotCandidates(ctx, actor, ser.WorkspaceID, &shots[i])
	}
	clips := drama.BuildPushClips(shots, assets)
	if len(clips) == 0 {
		return "", 0, drama.ErrValidation("shots", "当前分集暂无可推送的分镜镜头")
	}
	if s.editor == nil {
		return "", 0, drama.ErrValidation("editor", "剪辑台推送服务尚未就绪")
	}
	if projectID != "" {
		updater, ok := s.editor.(EditorMediaUpdater)
		if !ok {
			return "", 0, drama.ErrValidation("editor_project_id", "当前剪辑台无法更新原工程")
		}
		if err := updater.ApplyDramaMedia(ctx, actor, ser.WorkspaceID, projectID, clips); err != nil {
			return "", 0, err
		}
		return projectID, len(clips), nil
	}
	projID, err := s.editor.ImportDramaEpisode(ctx, actor, ser.WorkspaceID, fmt.Sprintf("%s · %s", ser.Title, ep.Title), clips)
	if err != nil {
		return "", 0, err
	}
	return projID, len(clips), nil
}

func (s *Service) FindEditorSource(ctx context.Context, actor iam.SubjectContext, workspaceID string, shotIDs []string) (*EditorSource, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, workspaceID); err != nil {
		return nil, err
	}
	reader, ok := s.store.(EditorSourceReader)
	if !ok || len(shotIDs) == 0 {
		return nil, nil
	}
	source, err := reader.FindEditorSource(ctx, workspaceID, shotIDs)
	if err != nil || source == nil {
		return source, err
	}
	series, err := s.store.GetSeries(ctx, source.SeriesID)
	if err != nil {
		return nil, err
	}
	if checkSeriesScope(actor, series) != nil {
		return nil, nil
	}
	return source, nil
}

func (s *Service) DraftStoryBible(ctx context.Context, actor iam.SubjectContext, seriesID string, in BibleDraftInput) (*BibleDraft, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	detail, err := s.GetSeriesDetail(ctx, actor, seriesID)
	if err != nil {
		return nil, err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, detail.Series.WorkspaceID); err != nil {
		return nil, err
	}
	req := BibleDraftRequest{
		SeriesTitle:  detail.Series.Title,
		WorldSetting: detail.Series.WorldSetting,
		StyleGuide:   detail.Series.StyleGuide,
		SceneIdea:    strings.TrimSpace(in.SceneIdea),
	}
	if in.EpisodeID != "" {
		found := false
		for _, ep := range detail.Episodes {
			if ep.ID == in.EpisodeID {
				req.Script = ep.ScriptText
				found = true
				break
			}
		}
		if !found {
			return nil, drama.ErrValidation("episode_id", "请选择当前系列中的分集")
		}
	}
	if strings.TrimSpace(req.Script) == "" && req.SceneIdea == "" {
		return nil, drama.ErrValidation("scene_idea", "请先选择已有剧本的分集，或填写场景灵感")
	}
	key := func(kind drama.AssetKind, name string) string {
		return string(kind) + ":" + strings.ToLower(strings.Join(strings.Fields(name), " "))
	}
	seen := make(map[string]bool, len(detail.Assets))
	for _, asset := range detail.Assets {
		seen[key(asset.Kind, asset.Name)] = true
		req.Assets = append(req.Assets, GeneratedAssetSpec{Kind: asset.Kind, Name: asset.Name, Description: asset.Description})
	}
	generator, ok := s.scriptGen.(BibleDraftGenerator)
	if !ok {
		return nil, iam.NewError(503, "provider_not_ready", "请配置漫剧剧本或 AI 导演文本模型")
	}
	draft, err := generator.GenerateBibleDraft(ctx, actor, detail.Series.WorkspaceID, req)
	if err != nil {
		return nil, err
	}
	if draft == nil {
		return nil, iam.NewError(502, "provider_error", "AI 未返回有效的设定草稿")
	}
	result := &BibleDraft{Assets: []GeneratedAssetSpec{}}
	if strings.TrimSpace(req.WorldSetting) == "" {
		result.WorldSetting = strings.TrimSpace(draft.WorldSetting)
	}
	if strings.TrimSpace(req.StyleGuide) == "" {
		result.StyleGuide = strings.TrimSpace(draft.StyleGuide)
	}
	for _, spec := range draft.Assets {
		spec.Name = strings.TrimSpace(spec.Name)
		spec.Description = strings.TrimSpace(spec.Description)
		id := key(spec.Kind, spec.Name)
		if spec.Name == "" || spec.Description == "" || seen[id] {
			continue
		}
		switch spec.Kind {
		case drama.AssetCharacter, drama.AssetScene, drama.AssetProp:
			seen[id] = true
			spec.VoiceID = ""
			result.Assets = append(result.Assets, spec)
		}
		if len(result.Assets) >= 16 {
			break
		}
	}
	return result, nil
}

func (s *Service) startGenerationRun(ctx context.Context, actor iam.SubjectContext, ser *drama.Series, episodeID, kind, summary string) *drama.GenerationRun {
	if s.runs == nil {
		return nil
	}
	id, err := s.newID("dgr")
	if err != nil {
		return nil
	}
	if len(summary) > 200 {
		summary = summary[:200]
	}
	now := time.Now().UTC()
	run := drama.GenerationRun{
		ID:            id,
		WorkspaceID:   ser.WorkspaceID,
		SeriesID:      ser.ID,
		EpisodeID:     episodeID,
		Kind:          kind,
		Status:        "running",
		PromptSummary: summary,
		CreatedBy:     actor.UserID,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	created, err := s.runs.CreateGenerationRun(ctx, run)
	if err != nil {
		return nil
	}
	return created
}

func (s *Service) finishGenerationRun(ctx context.Context, run *drama.GenerationRun, resultEpID string, shotCount int, modelCode string, runErr error) {
	if s.runs == nil || run == nil {
		return
	}
	now := time.Now().UTC()
	run.UpdatedAt = now
	run.CompletedAt = &now
	run.ResultEpisodeID = resultEpID
	run.ShotCount = shotCount
	run.ModelCode = modelCode
	if runErr != nil {
		run.Status = "failed"
		run.ErrorMessage = runErr.Error()
	} else {
		run.Status = "succeeded"
		run.ErrorMessage = ""
	}
	_ = s.runs.UpdateGenerationRun(ctx, *run)
}

func (s *Service) ListGenerationRuns(ctx context.Context, actor iam.SubjectContext, seriesID string) ([]drama.GenerationRun, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if s.runs == nil {
		return []drama.GenerationRun{}, nil
	}
	ser, err := s.store.GetSeries(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	items, err := s.runs.ListGenerationRuns(ctx, seriesID, 20)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []drama.GenerationRun{}, nil
	}
	return items, nil
}

// GenerateEpisodeFromScene turns a short creative scene prompt into a structured episode script,
// Story Bible fixed assets, and optional linked 10-element storyboard shots.
func (s *Service) GenerateEpisodeFromScene(ctx context.Context, actor iam.SubjectContext, seriesID string, in GenerateFromSceneInput) (*GenerateFromSceneResult, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	idea := strings.TrimSpace(in.SceneIdea)
	if idea == "" {
		return nil, drama.ErrValidation("scene_idea", "场景创意描述不能为空")
	}
	ser, err := s.store.GetSeries(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}

	targetShots := in.TargetShots
	if targetShots <= 0 || targetShots > 12 {
		targetShots = 4
	}
	genre := strings.TrimSpace(in.Genre)
	if genre == "" {
		genre = "现代科技漫剧"
	}

	run := s.startGenerationRun(ctx, actor, ser, "", "script", idea)
	failRun := func(e error) error {
		s.finishGenerationRun(context.Background(), run, "", 0, "", e)
		return e
	}

	existingAssets, err := s.store.ListAssets(ctx, seriesID)
	if err != nil {
		return nil, failRun(err)
	}
	existingSpecs := make([]GeneratedAssetSpec, 0, len(existingAssets))
	for _, ea := range existingAssets {
		existingSpecs = append(existingSpecs, GeneratedAssetSpec{
			Kind:        ea.Kind,
			Name:        ea.Name,
			Description: ea.Description,
			VoiceID:     ea.VoiceID,
		})
	}

	existingEps, err := s.store.ListEpisodes(ctx, seriesID)
	if err != nil {
		return nil, failRun(err)
	}
	epNumber := in.EpisodeNumber
	if epNumber <= 0 {
		maxEp := 0
		for _, ex := range existingEps {
			if ex.EpisodeNumber > maxEp {
				maxEp = ex.EpisodeNumber
			}
		}
		epNumber = maxEp + 1
	}

	var priorEps []drama.Episode
	for _, ex := range existingEps {
		if ex.EpisodeNumber < epNumber {
			priorEps = append(priorEps, ex)
		}
	}
	sort.Slice(priorEps, func(i, j int) bool {
		return priorEps[i].EpisodeNumber < priorEps[j].EpisodeNumber
	})
	if len(priorEps) > 3 {
		priorEps = priorEps[len(priorEps)-3:]
	}
	previousSummaries := make([]PreviousEpisodeSummary, 0, len(priorEps))
	for _, pe := range priorEps {
		summary := PreviousEpisodeSummary{
			EpisodeNumber: pe.EpisodeNumber,
			Title:         pe.Title,
			ScriptSummary: trimTitle(strings.ReplaceAll(pe.ScriptText, "\n", " "), 220),
			StateSummary:  strings.TrimSpace(pe.StateSummary),
		}
		if peShots, sErr := s.store.ListShots(ctx, pe.ID); sErr == nil && len(peShots) > 0 {
			last := peShots[0]
			for _, ps := range peShots[1:] {
				if ps.SequenceNo >= last.SequenceNo {
					last = ps
				}
			}
			summary.EndingShotTitle = last.Title
			summary.EndingShotAction = trimTitle(last.TenElements.SubjectAction, 140)
			summary.EndingDialogue = trimTitle(last.TenElements.Dialogue, 100)
		}
		previousSummaries = append(previousSummaries, summary)
	}

	var generated *GeneratedScriptResult
	if s.scriptGen != nil {
		generated, err = s.scriptGen.GenerateScript(ctx, GenerateScriptRequest{
			SeriesTitle:      ser.Title,
			WorldSetting:     ser.WorldSetting,
			StyleGuide:       ser.StyleGuide,
			SceneIdea:        idea,
			Genre:            genre,
			TargetShots:      targetShots,
			ExistingAssets:   existingSpecs,
			PreviousEpisodes: previousSummaries,
		})
		if err != nil {
			return nil, failRun(err)
		}
	} else {
		generated = fallbackGenerateScript(ser.Title, idea, genre, targetShots)
	}

	epTitle := strings.TrimSpace(in.EpisodeTitle)
	if epTitle == "" {
		epTitle = strings.TrimSpace(generated.EpisodeTitle)
	}
	if epTitle == "" {
		epTitle = fmt.Sprintf("第%d集", epNumber)
	}

	allSeriesAssets := make([]drama.BibleAsset, 0, len(existingAssets)+len(generated.Assets))
	allSeriesAssets = append(allSeriesAssets, existingAssets...)
	allByID := make(map[string]int, len(allSeriesAssets))
	for i, ea := range allSeriesAssets {
		allByID[ea.ID] = i
	}
	persistedAssets := make([]drama.BibleAsset, 0, len(generated.Assets))
	seenGeneratedKeys := make(map[string]bool, len(generated.Assets))
	for _, spec := range generated.Assets {
		normKey := string(spec.Kind) + ":" + normalizeAssetMatchKey(spec.Name, false)
		baseKey := string(spec.Kind) + ":" + normalizeAssetMatchKey(spec.Name, true)
		if normalizeAssetMatchKey(spec.Name, false) == "" || seenGeneratedKeys[normKey] || seenGeneratedKeys[baseKey] {
			continue
		}
		seenGeneratedKeys[normKey] = true
		seenGeneratedKeys[baseKey] = true
		var matched *drama.BibleAsset
		for i := range allSeriesAssets {
			ea := &allSeriesAssets[i]
			if ea.Kind != spec.Kind {
				continue
			}
			eaNorm := normalizeAssetMatchKey(ea.Name, false)
			eaBase := normalizeAssetMatchKey(ea.Name, true)
			specNorm := normalizeAssetMatchKey(spec.Name, false)
			specBase := normalizeAssetMatchKey(spec.Name, true)
			if eaNorm == specNorm || (eaBase != "" && eaBase == specBase) {
				matched = ea
				break
			}
		}
		if matched != nil {
			if strings.TrimSpace(matched.Description) == "" && strings.TrimSpace(spec.Description) != "" {
				voiceID := matched.VoiceID
				if strings.TrimSpace(voiceID) == "" {
					voiceID = spec.VoiceID
				}
				saved, upsertErr := s.UpsertAsset(ctx, actor, seriesID, UpsertAssetInput{
					ID:           matched.ID,
					Kind:         matched.Kind,
					Name:         matched.Name,
					Description:  spec.Description,
					RefImageURLs: matched.RefImageURLs,
					VoiceID:      voiceID,
					StyleTokens:  matched.StyleTokens,
				})
				if upsertErr != nil {
					return nil, failRun(upsertErr)
				}
				if idx, ok := allByID[saved.ID]; ok {
					allSeriesAssets[idx] = *saved
				}
				persistedAssets = append(persistedAssets, *saved)
			} else {
				persistedAssets = append(persistedAssets, *matched)
			}
			continue
		}
		saved, upsertErr := s.UpsertAsset(ctx, actor, seriesID, UpsertAssetInput{
			Kind:        spec.Kind,
			Name:        spec.Name,
			Description: spec.Description,
			VoiceID:     spec.VoiceID,
		})
		if upsertErr != nil {
			return nil, failRun(upsertErr)
		}
		allByID[saved.ID] = len(allSeriesAssets)
		allSeriesAssets = append(allSeriesAssets, *saved)
		persistedAssets = append(persistedAssets, *saved)
	}

	ep, err := s.CreateEpisode(ctx, actor, seriesID, CreateEpisodeInput{
		EpisodeNumber: epNumber,
		Title:         epTitle,
		ScriptText:    generated.ScriptText,
	})
	if err != nil {
		return nil, failRun(err)
	}

	var persistedShots []drama.Shot
	if in.AutoStoryboard {
		persistedShots, err = s.persistGeneratedShots(ctx, actor, ep, allSeriesAssets, generated.Shots)
		if err != nil {
			return nil, failRun(err)
		}
	}
	if persistedShots == nil {
		persistedShots = []drama.Shot{}
	}

	s.finishGenerationRun(context.Background(), run, ep.ID, len(persistedShots), generated.EngineSource, nil)
	return &GenerateFromSceneResult{
		Episode:      *ep,
		Assets:       persistedAssets,
		Shots:        persistedShots,
		EngineSource: generated.EngineSource,
	}, nil
}

// GenerateStoryboardFromEpisode decomposes an existing episode's script paragraphs into linked 10-element shots.
func (s *Service) GenerateStoryboardFromEpisode(ctx context.Context, actor iam.SubjectContext, episodeID string) (*GenerateStoryboardResultPayload, error) {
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
	if err := s.checkWorkspaceAccess(ctx, actor, ser.WorkspaceID); err != nil {
		return nil, err
	}
	if err := checkSeriesScope(actor, ser); err != nil {
		return nil, err
	}
	assets, err := s.store.ListAssets(ctx, ep.SeriesID)
	if err != nil {
		return nil, err
	}

	run := s.startGenerationRun(ctx, actor, ser, ep.ID, "storyboard", ep.Title)
	failRun := func(e error) error {
		s.finishGenerationRun(context.Background(), run, ep.ID, 0, "", e)
		return e
	}

	var genRes *GenerateStoryboardResult
	if s.scriptGen != nil {
		genRes, err = s.scriptGen.GenerateStoryboard(ctx, GenerateStoryboardRequest{
			SeriesTitle: ser.Title,
			Episode:     *ep,
			Assets:      assets,
			Paragraphs:  ep.Paragraphs,
			TargetShots: len(ep.Paragraphs),
		})
		if err != nil {
			return nil, failRun(err)
		}
	} else {
		genRes = fallbackGenerateStoryboard(ep.Paragraphs)
	}

	savedShots, err := s.persistGeneratedShots(ctx, actor, ep, assets, genRes.Shots)
	if err != nil {
		return nil, failRun(err)
	}
	s.finishGenerationRun(context.Background(), run, ep.ID, len(savedShots), genRes.EngineSource, nil)
	return &GenerateStoryboardResultPayload{
		EpisodeID:    ep.ID,
		Shots:        savedShots,
		EngineSource: genRes.EngineSource,
	}, nil
}

func normalizeAssetMatchKey(name string, stripParens bool) string {
	s := strings.TrimSpace(name)
	s = strings.ReplaceAll(s, "《", "")
	s = strings.ReplaceAll(s, "》", "")
	if stripParens {
		for _, open := range []string{"（", "("} {
			if idx := strings.Index(s, open); idx > 0 {
				s = strings.TrimSpace(s[:idx])
			}
		}
		if idx := strings.Index(s, "·"); idx > 0 {
			// Keep full name unless parenthetical suffix was stripped; only trim whitespace below.
		}
	}
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func selectShotPinnedAssets(allAssets []drama.BibleAsset, title string, ten drama.TenElements, para *drama.ScriptParagraph) []drama.AssetPinRef {
	var textParts []string
	textParts = append(textParts, title, ten.SubjectAction, ten.Dialogue)
	if para != nil {
		textParts = append(textParts, para.Speaker, para.Text)
	}
	combined := strings.ToLower(strings.Join(textParts, " "))

	matchedChars := make([]drama.BibleAsset, 0)
	allChars := make([]drama.BibleAsset, 0)
	matchedScenes := make([]drama.BibleAsset, 0)
	matchedProps := make([]drama.BibleAsset, 0)
	seenID := make(map[string]bool)

	assetMatches := func(a drama.BibleAsset) bool {
		full := normalizeAssetMatchKey(a.Name, false)
		base := normalizeAssetMatchKey(a.Name, true)
		if full != "" && strings.Contains(combined, full) {
			return true
		}
		if base != "" && len([]rune(base)) >= 2 && strings.Contains(combined, base) {
			return true
		}
		return false
	}

	for _, a := range allAssets {
		switch a.Kind {
		case drama.AssetCharacter:
			allChars = append(allChars, a)
			if assetMatches(a) {
				matchedChars = append(matchedChars, a)
			}
		case drama.AssetScene:
			if len(matchedScenes) < 2 && assetMatches(a) {
				matchedScenes = append(matchedScenes, a)
			}
		case drama.AssetProp:
			if len(matchedProps) < 2 && assetMatches(a) {
				matchedProps = append(matchedProps, a)
			}
		}
	}

	isMultiCharHint := strings.Contains(combined, "二人") ||
		strings.Contains(combined, "两人") ||
		strings.Contains(combined, "双人") ||
		strings.Contains(combined, "一起")
	if isMultiCharHint && len(matchedChars) < 2 {
		for _, ch := range allChars {
			if len(matchedChars) >= 2 {
				break
			}
			exists := false
			for _, m := range matchedChars {
				if m.ID == ch.ID {
					exists = true
					break
				}
			}
			if !exists {
				matchedChars = append(matchedChars, ch)
			}
		}
	}
	if len(matchedChars) == 0 && len(allChars) > 0 {
		matchedChars = append(matchedChars, allChars[0])
	}

	pins := make([]drama.AssetPinRef, 0, len(matchedChars)+len(matchedScenes)+len(matchedProps))
	appendPin := func(ast drama.BibleAsset) {
		if seenID[ast.ID] {
			return
		}
		seenID[ast.ID] = true
		pins = append(pins, drama.AssetPinRef{
			AssetID:       ast.ID,
			AssetKind:     ast.Kind,
			PinnedVersion: ast.LockedVer,
			VoiceID:       ast.VoiceID,
		})
	}
	for _, a := range matchedChars {
		appendPin(a)
	}
	for _, a := range matchedScenes {
		appendPin(a)
	}
	for _, a := range matchedProps {
		appendPin(a)
	}
	return pins
}

func (s *Service) persistGeneratedShots(ctx context.Context, actor iam.SubjectContext, ep *drama.Episode, assets []drama.BibleAsset, specs []GeneratedShotSpec) ([]drama.Shot, error) {
	saved := make([]drama.Shot, 0, len(specs))
	for idx, spec := range specs {
		paraID := ""
		var paraPtr *drama.ScriptParagraph
		if len(ep.Paragraphs) > 0 {
			pIdx := spec.ParagraphIndex
			if pIdx < 0 || pIdx >= len(ep.Paragraphs) {
				pIdx = idx % len(ep.Paragraphs)
			}
			paraID = ep.Paragraphs[pIdx].ID
			p := ep.Paragraphs[pIdx]
			paraPtr = &p
		}
		ten := spec.TenElements
		if ten.DurationSec <= 0 {
			ten.DurationSec = 5
		} else if ten.DurationSec > 10 {
			ten.DurationSec = 10
		}
		if ten.AspectRatio == "" {
			ten.AspectRatio = "16:9"
		}
		pins := selectShotPinnedAssets(assets, spec.Title, ten, paraPtr)
		sh, err := s.UpsertShot(ctx, actor, ep.ID, UpsertShotInput{
			SequenceNo:        idx + 1,
			SourceParagraphID: paraID,
			Title:             spec.Title,
			TenElements:       ten,
			PinnedAssets:      pins,
		})
		if err != nil {
			return nil, err
		}
		saved = append(saved, *sh)
	}
	return saved, nil
}

func fallbackGenerateScript(seriesTitle, sceneIdea, genre string, targetShots int) *GeneratedScriptResult {
	scriptLines := []string{
		fmt.Sprintf("旁白：在《%s》（%s）的世界中，故事围绕“%s”拉开帷幕。", seriesTitle, genre, sceneIdea),
		"主角林岚：所有传感器都已校准，这一次我们必须在窗口期内完成部署。",
		"搭档沈默：核心算力与画面通道全部就绪，主控屏信号稳定。",
		"旁白：灯光聚焦主舞台，画面逐渐拉升，一场面向未来的创作序章正式开启。",
	}
	scriptText := strings.Join(scriptLines, "\n")
	paras := drama.SplitScriptParagraphs(scriptText)
	sb := fallbackGenerateStoryboard(paras)
	if targetShots > 0 && len(sb.Shots) > targetShots {
		sb.Shots = sb.Shots[:targetShots]
	}
	return &GeneratedScriptResult{
		EpisodeTitle: "第1集 · " + trimTitle(sceneIdea, 16),
		ScriptText:   scriptText,
		Assets: []GeneratedAssetSpec{
			{
				Kind:        drama.AssetCharacter,
				Name:        "林岚",
				Description: "主角视觉导演，深灰极简工装外套，佩戴AR光学目镜",
				VoiceID:     "voice_corp_narrator",
			},
			{
				Kind:        drama.AssetScene,
				Name:        trimTitle(sceneIdea, 18),
				Description: fmt.Sprintf("%s核心主场景，低饱和光学暗房搭配冷暖双色光影", genre),
			},
		},
		Shots:        sb.Shots,
		EngineSource: "builtin_planner",
	}
}

func fallbackGenerateStoryboard(paragraphs []drama.ScriptParagraph) *GenerateStoryboardResult {
	movements := []string{"缓慢推进", "平摇横移", "轻微跟拍", "拉远全景"}
	sizes := []string{"全景", "中近景", "特写", "大远景"}
	shots := make([]GeneratedShotSpec, 0, len(paragraphs))
	for i, p := range paragraphs {
		dialogue := p.Text
		if p.Speaker != "" {
			dialogue = p.Speaker + "：" + p.Text
		}
		shots = append(shots, GeneratedShotSpec{
			ParagraphIndex: i,
			Title:          fmt.Sprintf("镜头 %d · %s", i+1, trimTitle(p.Text, 12)),
			TenElements: drama.TenElements{
				ShotSize:       sizes[i%len(sizes)],
				CameraAngle:    "平视",
				CameraMovement: movements[i%len(movements)],
				SubjectAction:  p.Text,
				Dialogue:       dialogue,
				Lighting:       "柔和侧逆光",
				Atmosphere:     "沉浸叙事感",
				SoundFX:        "环境氛围音",
				DurationSec:    4,
				AspectRatio:    "16:9",
			},
		})
	}
	return &GenerateStoryboardResult{
		Shots:        shots,
		EngineSource: "builtin_planner",
	}
}

func trimTitle(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes])
}

func resolveShotVoiceID(ep *drama.Episode, sh *drama.Shot, assets []drama.BibleAsset) string {
	if sh == nil {
		return ""
	}
	assetByID := make(map[string]drama.BibleAsset, len(assets))
	for _, a := range assets {
		assetByID[a.ID] = a
	}

	speaker := ""
	if ep != nil && strings.TrimSpace(sh.SourceParagraphID) != "" {
		for _, p := range ep.Paragraphs {
			if p.ID == sh.SourceParagraphID && strings.TrimSpace(p.Speaker) != "" {
				speaker = strings.TrimSpace(p.Speaker)
				break
			}
		}
	}
	if speaker == "" {
		dialogue := strings.TrimSpace(sh.TenElements.Dialogue)
		for _, sep := range []string{"：", ":"} {
			if pos := strings.Index(dialogue, sep); pos > 0 && pos < 24 {
				speaker = strings.TrimSpace(dialogue[:pos])
				break
			}
		}
	}

	matchSpeaker := func(name, spk string) bool {
		n := strings.ToLower(strings.TrimSpace(name))
		s := strings.ToLower(strings.TrimSpace(spk))
		if n == "" || s == "" {
			return false
		}
		return n == s || strings.Contains(n, s) || strings.Contains(s, n)
	}

	lowerSpeaker := strings.ToLower(speaker)
	if lowerSpeaker == "旁白" || lowerSpeaker == "narrator" {
		for _, pin := range sh.PinnedAssets {
			if a, ok := assetByID[pin.AssetID]; ok && a.Kind == drama.AssetCharacter && matchSpeaker(a.Name, speaker) {
				if v := strings.TrimSpace(pin.VoiceID); v != "" {
					return v
				}
				if v := strings.TrimSpace(a.VoiceID); v != "" {
					return v
				}
			}
		}
		for _, a := range assets {
			if a.Kind == drama.AssetCharacter && matchSpeaker(a.Name, speaker) && strings.TrimSpace(a.VoiceID) != "" {
				return strings.TrimSpace(a.VoiceID)
			}
		}
		return "voice_corp_narrator"
	}

	if speaker != "" {
		for _, pin := range sh.PinnedAssets {
			a, ok := assetByID[pin.AssetID]
			if !ok || a.Kind != drama.AssetCharacter || !matchSpeaker(a.Name, speaker) {
				continue
			}
			if v := strings.TrimSpace(pin.VoiceID); v != "" {
				return v
			}
			if v := strings.TrimSpace(a.VoiceID); v != "" {
				return v
			}
		}
		for _, a := range assets {
			if a.Kind == drama.AssetCharacter && matchSpeaker(a.Name, speaker) && strings.TrimSpace(a.VoiceID) != "" {
				return strings.TrimSpace(a.VoiceID)
			}
		}
	}

	for _, pin := range sh.PinnedAssets {
		if pin.AssetKind == drama.AssetCharacter && strings.TrimSpace(pin.VoiceID) != "" {
			return strings.TrimSpace(pin.VoiceID)
		}
		if a, ok := assetByID[pin.AssetID]; ok && a.Kind == drama.AssetCharacter && strings.TrimSpace(a.VoiceID) != "" {
			return strings.TrimSpace(a.VoiceID)
		}
	}
	return ""
}

func sanitizeVisualAssetDesc(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	// Strip turnaround/character-sheet annotations so single-frame image models don't draw multi-panel sheets.
	for _, marker := range []string{"侧面——", "侧面:", "侧面：", "背面——", "背面:", "背面："} {
		if idx := strings.Index(trimmed, marker); idx > 0 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
	}
	replacer := strings.NewReplacer(
		"三视图设定：", "",
		"三视图设定:", "",
		"三视图：", "",
		"三视图:", "",
		"三视图一致锁定", "",
		"三视图", "",
		"正面——", "",
		"设定图", "",
		"立绘", "",
		"分格", "",
	)
	cleaned := strings.Trim(strings.TrimSpace(replacer.Replace(trimmed)), "；;，,。.")
	return trimTitle(cleaned, 120)
}
