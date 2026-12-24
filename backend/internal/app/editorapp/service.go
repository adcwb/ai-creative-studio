package editorapp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

const (
	PermissionWorkspaceRead  = "project:workspace:read"
	PermissionWorkspaceWrite = "project:workspace:write"
)

type Service struct {
	store     Store
	exporter  DraftExporter
	renders   RenderDispatcher
	ids       IDGenerator
	wsChecker WorkspaceAccessChecker
	planner   RoughCutPlanner
}

func NewService(store Store, exporter DraftExporter, renders RenderDispatcher, ids IDGenerator) *Service {
	return &Service{store: store, exporter: exporter, renders: renders, ids: ids}
}

func (s *Service) SetWorkspaceChecker(checker WorkspaceAccessChecker) {
	s.wsChecker = checker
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
		return iam.NewError(403, "permission_denied", "缺少有声剪辑台读取权限")
	}
	return nil
}

func requireWrite(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !iam.HasPermission(actor.Access, PermissionWorkspaceWrite) {
		return iam.NewError(403, "permission_denied", "缺少有声剪辑台编辑权限")
	}
	return nil
}

func checkProjectScope(actor iam.SubjectContext, p *editor.Project) error {
	if actor.Access.IsSuperAdmin {
		return nil
	}
	target := iam.ResourceAccessTarget{
		OwnerUserID: p.OwnerUserID,
		OwnerDeptID: p.DeptID,
	}
	if !iam.CanAccessData(actor, target) {
		return iam.NewError(403, "permission_denied", "当前角色无权跨部门访问该剪辑工程")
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

func defaultTracks() []editor.TimelineTrack {
	return []editor.TimelineTrack{
		{ID: "tr_video", Kind: editor.TrackVideo, Name: "主视频轨", Clips: []editor.TimelineClip{}},
		{ID: "tr_voice", Kind: editor.TrackVoice, Name: "角色配音轨", Clips: []editor.TimelineClip{}},
		{ID: "tr_bgm", Kind: editor.TrackBGM, Name: "背景音乐轨 (自动闪避)", Clips: []editor.TimelineClip{}},
		{ID: "tr_sub", Kind: editor.TrackSubtitle, Name: "字幕轨", Clips: []editor.TimelineClip{}},
	}
}

func (s *Service) ListProjects(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]editor.Project, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if strings.TrimSpace(workspaceID) == "" {
		workspaceID = "ws_default"
	}
	if err := s.checkWorkspaceAccess(ctx, actor, workspaceID); err != nil {
		return nil, err
	}
	items, err := s.store.ListProjects(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	visible := make([]editor.Project, 0, len(items))
	for _, p := range items {
		if err := checkProjectScope(actor, &p); err == nil {
			visible = append(visible, p)
		}
	}
	return visible, nil
}

func (s *Service) GetProject(ctx context.Context, actor iam.SubjectContext, projectID string) (*editor.Project, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	p, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, p.WorkspaceID); err != nil {
		return nil, err
	}
	if err := checkProjectScope(actor, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Service) CreateProject(ctx context.Context, actor iam.SubjectContext, in CreateProjectInput) (*editor.Project, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	if err := s.checkWorkspaceAccess(ctx, actor, wsID); err != nil {
		return nil, err
	}
	id, err := s.newID("ed")
	if err != nil {
		return nil, err
	}
	tracks := in.Tracks
	if len(tracks) == 0 {
		tracks = defaultTracks()
	}
	ducking := editor.DefaultDucking()
	if in.Ducking != nil {
		ducking = *in.Ducking
	}
	deptID := actor.PrimaryDeptID
	if deptID == "" {
		deptID = iam.PendingDepartmentID
	}
	now := time.Now().UTC()
	p := editor.Project{
		ID:            id,
		WorkspaceID:   wsID,
		OwnerUserID:   actor.UserID,
		DeptID:        deptID,
		Title:         in.Title,
		FPS:           in.FPS,
		Width:         in.Width,
		Height:        in.Height,
		Tracks:        tracks,
		Ducking:       ducking,
		SubtitleStyle: in.SubtitleStyle,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := editor.ValidateProject(&p); err != nil {
		return nil, err
	}
	return s.store.CreateProject(ctx, p)
}

func (s *Service) UpdateProject(ctx context.Context, actor iam.SubjectContext, projectID string, in UpdateProjectInput) (*editor.Project, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	p, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, p.WorkspaceID); err != nil {
		return nil, err
	}
	if err := checkProjectScope(actor, p); err != nil {
		return nil, err
	}
	if in.Title != nil {
		p.Title = *in.Title
	}
	if in.FPS != nil {
		p.FPS = *in.FPS
	}
	if in.Width != nil {
		p.Width = *in.Width
	}
	if in.Height != nil {
		p.Height = *in.Height
	}
	if in.Tracks != nil {
		p.Tracks = in.Tracks
	}
	if in.Ducking != nil {
		p.Ducking = *in.Ducking
	}
	if in.SubtitleStyle != nil {
		p.SubtitleStyle = in.SubtitleStyle
	}
	p.UpdatedAt = time.Now().UTC()
	if err := editor.ValidateProject(p); err != nil {
		return nil, err
	}
	return s.store.UpdateProject(ctx, *p)
}

func (s *Service) DeleteProject(ctx context.Context, actor iam.SubjectContext, projectID string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	p, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, p.WorkspaceID); err != nil {
		return err
	}
	if err := checkProjectScope(actor, p); err != nil {
		return err
	}
	return s.store.DeleteProject(ctx, projectID)
}

func (s *Service) ImportFromDrama(ctx context.Context, actor iam.SubjectContext, workspaceID, title string, clips []DramaClipImport) (*editor.Project, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if len(clips) == 0 {
		return nil, editor.ErrValidation("clips", "待导入镜头列表不能为空")
	}
	videoClips := make([]editor.TimelineClip, 0, len(clips))
	voiceClips := make([]editor.TimelineClip, 0)
	subClips := make([]editor.TimelineClip, 0)

	cursorMS := 0
	for i, c := range clips {
		dur := c.DurationMS
		if dur <= 0 {
			dur = 4000
		}
		hasVoiceAudio := strings.TrimSpace(c.Dialogue) != "" && strings.TrimSpace(c.VoiceAudioURL) != ""
		videoVolume := 1.0
		if hasVoiceAudio {
			videoVolume = 0
		}
		vClip := editor.TimelineClip{
			ID:         fmt.Sprintf("v_%s_%d", c.ShotID, i+1),
			Label:      c.Title,
			MediaURL:   c.MediaURL,
			StartMS:    cursorMS,
			DurationMS: dur,
			TrimInMS:   0,
			TrimOutMS:  dur,
			Volume:     videoVolume,
		}
		videoClips = append(videoClips, vClip)

		if strings.TrimSpace(c.Dialogue) != "" {
			if hasVoiceAudio {
				voiceClips = append(voiceClips, editor.TimelineClip{
					ID:         fmt.Sprintf("vo_%s_%d", c.ShotID, i+1),
					Label:      c.Title + " · 配音",
					MediaURL:   strings.TrimSpace(c.VoiceAudioURL),
					StartMS:    vClip.StartMS,
					DurationMS: dur,
					TrimInMS:   0,
					TrimOutMS:  dur,
					Volume:     1,
					VoiceID:    c.VoiceID,
					Text:       c.Dialogue,
				})
			}
			subClips = append(subClips, editor.TimelineClip{
				ID:         fmt.Sprintf("sub_%s_%d", c.ShotID, i+1),
				Label:      c.Title,
				StartMS:    vClip.StartMS,
				DurationMS: dur,
				TrimInMS:   0,
				TrimOutMS:  dur,
				Volume:     1,
				Text:       c.Dialogue,
			})
		}
		cursorMS = vClip.StartMS + dur
	}

	tracks := []editor.TimelineTrack{
		{ID: "tr_video", Kind: editor.TrackVideo, Name: "主视频轨", Clips: videoClips},
		{ID: "tr_voice", Kind: editor.TrackVoice, Name: "角色配音轨", Clips: voiceClips},
		{ID: "tr_bgm", Kind: editor.TrackBGM, Name: "背景音乐轨 (自动闪避)", Clips: []editor.TimelineClip{}},
		{ID: "tr_sub", Kind: editor.TrackSubtitle, Name: "字幕轨", Clips: subClips},
	}

	width, height := 1920, 1080
	switch strings.TrimSpace(clips[0].AspectRatio) {
	case "9:16":
		width, height = 1080, 1920
	case "3:4":
		width, height = 1080, 1440
	case "4:3":
		width, height = 1440, 1080
	case "1:1":
		width, height = 1080, 1080
	}

	return s.CreateProject(ctx, actor, CreateProjectInput{
		WorkspaceID: workspaceID,
		Title:       title,
		Width:       width,
		Height:      height,
		Tracks:      tracks,
	})
}

// DramaShotID recognizes the clip IDs used by storyboard imports, including existing projects.
func DramaShotID(clipID string) string {
	rest, ok := strings.CutPrefix(clipID, "v_")
	index := strings.LastIndexByte(rest, '_')
	if !ok || index <= 0 {
		return ""
	}
	ordinal, err := strconv.Atoi(rest[index+1:])
	if err != nil || ordinal <= 0 {
		return ""
	}
	return rest[:index]
}

func (s *Service) ApplyDramaMedia(ctx context.Context, actor iam.SubjectContext, workspaceID, projectID string, clips []DramaClipImport) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	project, err := s.GetProject(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if project.WorkspaceID != workspaceID {
		return editor.ErrValidation("editor_project_id", "原剪辑工程和分集必须位于同一工作空间")
	}
	byShot := make(map[string]DramaClipImport, len(clips))
	for _, clip := range clips {
		byShot[clip.ShotID] = clip
	}
	matches, added := 0, 0
	voiceBackfilled := make(map[string]bool)
	var voiceTrack *editor.TimelineTrack
	for ti := range project.Tracks {
		if project.Tracks[ti].Kind == editor.TrackVoice {
			voiceTrack = &project.Tracks[ti]
			break
		}
	}
	hasVoiceForShot := func(shotID string) bool {
		if voiceTrack == nil {
			return false
		}
		prefix := "vo_" + shotID + "_"
		for _, vc := range voiceTrack.Clips {
			if strings.HasPrefix(vc.ID, prefix) && strings.TrimSpace(vc.MediaURL) != "" {
				return true
			}
		}
		return false
	}
	isStillImage := func(raw string) bool {
		clean := strings.ToLower(strings.Split(strings.TrimSpace(raw), "?")[0])
		for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp"} {
			if strings.HasSuffix(clean, ext) {
				return true
			}
		}
		return false
	}
	for ti := range project.Tracks {
		track := &project.Tracks[ti]
		if track.Kind != editor.TrackVideo {
			continue
		}
		for ci := range track.Clips {
			clip := &track.Clips[ci]
			shotID := DramaShotID(clip.ID)
			source, ok := byShot[shotID]
			if !ok {
				continue
			}
			matches++
			current := strings.TrimSpace(clip.MediaURL)
			media := strings.TrimSpace(source.MediaURL)
			isStill := isStillImage(current)
			if (current == "" || strings.HasPrefix(current, "s3://") || isStill) && source.HasVideo && media != "" && !strings.HasPrefix(media, "s3://") && current != media {
				clip.MediaURL = media
				added++
			}
			voiceURL := strings.TrimSpace(source.VoiceAudioURL)
			if voiceTrack != nil && voiceURL != "" && !strings.HasPrefix(voiceURL, "s3://") && !voiceBackfilled[shotID] && !hasVoiceForShot(shotID) {
				voiceBackfilled[shotID] = true
				clip.Volume = 0
				voiceTrack.Clips = append(voiceTrack.Clips, editor.TimelineClip{
					ID:         fmt.Sprintf("vo_%s_%d", shotID, ci+1),
					Label:      source.Title + " · 配音",
					MediaURL:   voiceURL,
					StartMS:    clip.StartMS,
					DurationMS: clip.DurationMS,
					TrimInMS:   0,
					TrimOutMS:  clip.DurationMS,
					Volume:     1,
					VoiceID:    source.VoiceID,
					Text:       source.Dialogue,
				})
				added++
			}
		}
	}
	if matches == 0 {
		return editor.ErrValidation("editor_project_id", "原剪辑工程没有与此分集对应的镜头")
	}
	if added == 0 {
		return nil
	}
	if err := editor.ValidateProject(project); err != nil {
		return err
	}
	if store, ok := s.store.(interface {
		UpdateImportedTracks(context.Context, editor.Project) error
	}); ok {
		return store.UpdateImportedTracks(ctx, *project)
	}
	project.UpdatedAt = time.Now().UTC()
	_, err = s.store.UpdateProject(ctx, *project)
	return err
}

func (s *Service) TriggerRenderMP4(ctx context.Context, actor iam.SubjectContext, projectID, subtitles string) (string, *editor.Project, error) {
	if err := requireWrite(actor); err != nil {
		return "", nil, err
	}
	p, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return "", nil, err
	}
	if err := checkProjectScope(actor, p); err != nil {
		return "", nil, err
	}
	if err := editor.ValidateProject(p); err != nil {
		return "", nil, err
	}
	totalMS := editor.ComputeTotalDurationMS(*p)
	if totalMS <= 0 {
		return "", nil, editor.ErrValidation("tracks_json", "请先向时间轴添加至少一个有效片段后再发起渲染")
	}

	if subtitles == "" {
		subtitles = "burn"
	}
	if subtitles != "burn" && subtitles != "embedded" && subtitles != "off" {
		return "", nil, editor.ErrValidation("subtitles", "不支持的字幕导出方式")
	}
	tok, err := s.newID("render")
	if err != nil {
		return "", nil, err
	}
	if s.renders == nil {
		return "", nil, editor.ErrValidation("render", "未配置渲染任务执行器")
	}
	taskID, err := s.renders.DispatchRenderTask(ctx, actor, RenderDispatchRequest{
		IdempotencyKey: "editor-render-" + tok,
		WorkspaceID:    p.WorkspaceID,
		ProjectID:      p.ID,
		Title:          p.Title,
		TotalMS:        totalMS,
		Extra: map[string]any{
			"project_id":      p.ID,
			"fps":             p.FPS,
			"width":           p.Width,
			"height":          p.Height,
			"ducking_windows": editor.ComputeBgmDuckingWindows(*p),
			"subtitles":       subtitles,
			"project":         *p,
		},
	})
	if err != nil {
		return "", nil, err
	}
	if taskID == "" {
		return "", nil, editor.ErrValidation("render", "渲染任务未创建")
	}
	// The queue transaction links the task. Never persist the submission-time tracks here.
	p.LastRenderTaskID = taskID
	p.LastRenderURL = ""
	return taskID, p, nil
}

func (s *Service) ExportJianYingDraft(ctx context.Context, actor iam.SubjectContext, projectID string) (string, []byte, error) {
	if err := requireRead(actor); err != nil {
		return "", nil, err
	}
	p, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return "", nil, err
	}
	if err := s.checkWorkspaceAccess(ctx, actor, p.WorkspaceID); err != nil {
		return "", nil, err
	}
	if err := checkProjectScope(actor, p); err != nil {
		return "", nil, err
	}
	if s.exporter == nil {
		return "", nil, editor.ErrValidation("exporter", "剪映草稿构建器未配置")
	}
	zipBytes, err := s.exporter.BuildZip(ctx, *p)
	if err != nil {
		return "", nil, err
	}
	filename := fmt.Sprintf("jianying-draft-%s.zip", p.ID)
	return filename, zipBytes, nil
}
