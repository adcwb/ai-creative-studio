package audioapp

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

const (
	PermissionWorkspaceRead  = "project:workspace:read"
	PermissionWorkspaceWrite = "project:workspace:write"
)

// Service orchestrates T-302 Voice Lab: enterprise voices, 5-15s zero-shot clone,
// multi-character line synthesis, word-level FunASR transcript editing, and SRT/VTT export.
type Service struct {
	store      Store
	dispatcher TaskDispatcher
	idGen      IDGenerator
	blobReader BlobReader
	now        func() time.Time
}

func (s *Service) SetBlobReader(reader BlobReader) {
	s.blobReader = reader
}

func NewService(store Store, dispatcher TaskDispatcher, idGen IDGenerator) *Service {
	return &Service{
		store:      store,
		dispatcher: dispatcher,
		idGen:      idGen,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) newID(prefix string) (string, error) {
	if s.idGen == nil {
		return "", audio.NewError(500, "internal_error", "ID 生成器未初始化")
	}
	tok, err := s.idGen.NewToken()
	if err != nil {
		return "", audio.NewError(500, "internal_error", "生成唯一标识失败")
	}
	if len(tok) > 16 {
		tok = tok[:16]
	}
	return prefix + tok, nil
}

func requireRead(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !iam.HasPermission(actor.Access, PermissionWorkspaceRead) && !iam.HasPermission(actor.Access, PermissionWorkspaceWrite) {
		return iam.NewError(403, "permission_denied", "缺少声音实验室访问权限")
	}
	return nil
}

func requireWrite(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if !iam.HasPermission(actor.Access, PermissionWorkspaceWrite) {
		return iam.NewError(403, "permission_denied", "缺少声音实验室编辑权限")
	}
	return nil
}

// --- Voice Library & Zero-Shot Cloning ---

func (s *Service) ListVoices(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]audio.VoiceProfile, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	return s.store.ListVoices(ctx, wsID, actor.PrimaryDeptID)
}

func (s *Service) CloneVoice(ctx context.Context, actor iam.SubjectContext, in CloneVoiceInput) (*audio.VoiceProfile, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	scope := strings.TrimSpace(in.Scope)
	if scope == "" {
		scope = "self"
	}
	if err := audio.ValidateVoiceClone(in.Name, in.ReferenceAudioURL, in.ReferenceDurationSec, scope); err != nil {
		return nil, err
	}
	id, err := s.newID("voc_")
	if err != nil {
		return nil, err
	}
	lang := strings.TrimSpace(in.Language)
	if lang == "" {
		lang = "zh-CN"
	}
	eng := strings.TrimSpace(in.Engine)
	if eng == "" || eng == "cosyvoice" {
		eng = "cosyvoice_2"
	}
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	deptID := actor.PrimaryDeptID
	if deptID == "" {
		deptID = iam.PendingDepartmentID
	}
	tags := in.Tags
	if tags == nil {
		tags = []string{}
	}
	now := s.now()
	return s.store.CreateVoice(ctx, audio.VoiceProfile{
		ID:                   id,
		WorkspaceID:          wsID,
		OwnerUserID:          actor.UserID,
		DeptID:               deptID,
		Scope:                scope,
		Name:                 strings.TrimSpace(in.Name),
		Language:             lang,
		Engine:               eng,
		ReferenceAudioURL:    strings.TrimSpace(in.ReferenceAudioURL),
		ReferenceDurationSec: in.ReferenceDurationSec,
		ReferenceTranscript:  strings.TrimSpace(in.ReferenceTranscript),
		Tags:                 tags,
		IsBuiltin:            false,
		CreatedAt:            now,
		UpdatedAt:            now,
	})
}

func (s *Service) DeleteVoice(ctx context.Context, actor iam.SubjectContext, id string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	v, err := s.store.GetVoice(ctx, id)
	if err != nil {
		return err
	}
	if v.IsBuiltin {
		return iam.NewError(403, "permission_denied", "内置企业标准音色不允许删除")
	}
	if v.OwnerUserID != actor.UserID && !actor.Access.IsSuperAdmin {
		return iam.NewError(403, "permission_denied", "无权删除他人创建的定制音色")
	}
	return s.store.DeleteVoice(ctx, id)
}

// --- Multi-Character Dubbing ---

func (s *Service) ListDubbingProjects(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]audio.DubbingProject, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	return s.store.ListDubbingProjects(ctx, wsID)
}

func (s *Service) CreateDubbingProject(ctx context.Context, actor iam.SubjectContext, in CreateDubbingProjectInput) (*audio.DubbingProject, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, audio.ErrInvalidInput("title", "配音工程标题不能为空")
	}
	for _, line := range in.Lines {
		if err := audio.ValidateDubbingLine(line); err != nil {
			return nil, err
		}
	}
	id, err := s.newID("dub_")
	if err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	lines := in.Lines
	if lines == nil {
		lines = []audio.DubbingLine{}
	}
	now := s.now()
	return s.store.CreateDubbingProject(ctx, audio.DubbingProject{
		ID:          id,
		WorkspaceID: wsID,
		OwnerUserID: actor.UserID,
		Title:       strings.TrimSpace(in.Title),
		Lines:       lines,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
}

func (s *Service) UpdateDubbingProject(ctx context.Context, actor iam.SubjectContext, id string, in UpdateDubbingProjectInput) (*audio.DubbingProject, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	existing, err := s.store.GetDubbingProject(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, line := range in.Lines {
		if err := audio.ValidateDubbingLine(line); err != nil {
			return nil, err
		}
	}
	if in.Title != nil && strings.TrimSpace(*in.Title) != "" {
		existing.Title = strings.TrimSpace(*in.Title)
	}
	if in.Lines != nil {
		existing.Lines = in.Lines
	}
	existing.UpdatedAt = s.now()
	return s.store.UpdateDubbingProject(ctx, *existing)
}

func (s *Service) SynthesizeDubbingLine(ctx context.Context, actor iam.SubjectContext, projectID, lineID string) (string, *audio.DubbingProject, error) {
	if err := requireWrite(actor); err != nil {
		return "", nil, err
	}
	proj, err := s.store.GetDubbingProject(ctx, projectID)
	if err != nil {
		return "", nil, err
	}
	if s.dispatcher == nil {
		return "", nil, audio.NewError(503, "provider_not_ready", "任务调度网关未就绪")
	}
	targetIdx := -1
	for i := range proj.Lines {
		if proj.Lines[i].ID == lineID {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return "", nil, audio.ErrNotFound("配音台词行不存在")
	}
	line := proj.Lines[targetIdx]
	if err := audio.ValidateDubbingLine(line); err != nil {
		return "", nil, err
	}
	idem, err := s.newID("tts_")
	if err != nil {
		return "", nil, err
	}
	taskID, err := s.dispatcher.DispatchTask(ctx, actor, TaskDispatchRequest{
		IdempotencyKey: idem,
		WorkspaceID:    proj.WorkspaceID,
		SlotCode:       "audio.tts_clone",
		Prompt:         line.Text,
		Extra: map[string]any{
			"kind":               "audio",
			"dubbing_project_id": proj.ID,
			"line_id":            line.ID,
			"voice_id":           line.VoiceID,
			"emotion":            line.Emotion,
			"speed":              line.Speed,
			"pause_ms":           line.PauseMS,
		},
	})
	if err != nil {
		return "", nil, err
	}
	proj.Lines[targetIdx].OutputTaskID = taskID
	proj.Lines[targetIdx].OutputURL = ""
	proj.UpdatedAt = s.now()
	return taskID, proj, nil
}

func (s *Service) DeleteDubbingProject(ctx context.Context, actor iam.SubjectContext, id string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	proj, err := s.store.GetDubbingProject(ctx, id)
	if err != nil {
		return err
	}
	if proj.OwnerUserID != actor.UserID && !actor.Access.IsSuperAdmin {
		return iam.NewError(403, "permission_denied", "无权删除他人创建的配音工程")
	}
	deleter, ok := s.store.(DubbingDeleteStore)
	if !ok {
		return audio.NewError(501, "unsupported", "当前存储不支持删除配音工程")
	}
	return deleter.DeleteDubbingProject(ctx, id)
}

// ExportDubbingBundle packages all synthesized line audio files, aligned SRT subtitles, and manifest.json into a ZIP archive.
func (s *Service) ExportDubbingBundle(ctx context.Context, actor iam.SubjectContext, projectID string) (string, []byte, error) {
	if err := requireRead(actor); err != nil {
		return "", nil, err
	}
	proj, err := s.store.GetDubbingProject(ctx, projectID)
	if err != nil {
		return "", nil, err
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

	var segs []audio.TranscriptSegment
	cursorMS := 0
	type exportedLine struct {
		ID            string `json:"id"`
		CharacterName string `json:"character_name"`
		VoiceID       string `json:"voice_id"`
		Text          string `json:"text"`
		File          string `json:"file,omitempty"`
		StartMS       int    `json:"start_ms"`
		EndMS         int    `json:"end_ms"`
	}
	var manifestLines []exportedLine

	const prefix = "/api/v1/media/"
	for idx, line := range proj.Lines {
		// Estimate speech duration (~240ms per CJK rune, min 1200ms) for aligned SRT timeline.
		estDur := max(1200, len([]rune(strings.TrimSpace(line.Text)))*240)
		if line.Speed > 0 {
			estDur = int(float64(estDur) / line.Speed)
		}
		startMS := cursorMS
		endMS := startMS + estDur
		cursorMS = endMS + max(0, line.PauseMS)

		entry := exportedLine{
			ID:            line.ID,
			CharacterName: line.CharacterName,
			VoiceID:       line.VoiceID,
			Text:          line.Text,
			StartMS:       startMS,
			EndMS:         endMS,
		}
		if s.blobReader != nil && strings.Contains(line.OutputURL, prefix) {
			key := path.Clean(strings.TrimLeft(line.OutputURL[strings.Index(line.OutputURL, prefix)+len(prefix):], "/"))
			if strings.HasPrefix(key, "assets/") || strings.HasPrefix(key, "outputs/") {
				if rc, gErr := s.blobReader.GetStream(ctx, key); gErr == nil {
					if data, rdErr := io.ReadAll(io.LimitReader(rc, 64<<20)); rdErr == nil && len(data) > 0 {
						ext := path.Ext(key)
						if ext == "" {
							ext = ".mp3"
						}
						rel := fmt.Sprintf("lines/%02d_%s%s", idx+1, line.ID, ext)
						if writeEntry(rel, data) == nil {
							entry.File = rel
						}
					}
					_ = rc.Close()
				}
			}
		}
		manifestLines = append(manifestLines, entry)
		if strings.TrimSpace(line.Text) != "" {
			segs = append(segs, audio.TranscriptSegment{
				ID:      line.ID,
				Speaker: line.CharacterName,
				Text:    line.Text,
				StartMS: startMS,
				EndMS:   endMS,
			})
		}
	}
	if len(segs) > 0 {
		_ = writeEntry("subtitles.srt", []byte(audio.FormatSRT(segs)))
	}
	manifestBytes, _ := json.MarshalIndent(map[string]any{
		"project_id": proj.ID,
		"title":      proj.Title,
		"lines":      manifestLines,
	}, "", "  ")
	if err := writeEntry("manifest.json", manifestBytes); err != nil {
		return "", nil, err
	}
	if err := zw.Close(); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("dubbing-%s.zip", proj.ID), buf.Bytes(), nil
}

// --- Smart Transcription & Word-Level Alignment ---

func (s *Service) ListTranscripts(ctx context.Context, actor iam.SubjectContext, workspaceID string) ([]audio.Transcript, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	return s.store.ListTranscripts(ctx, wsID)
}

func (s *Service) CreateTranscript(ctx context.Context, actor iam.SubjectContext, in CreateTranscriptInput) (*audio.Transcript, string, error) {
	if err := requireWrite(actor); err != nil {
		return nil, "", err
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, "", audio.ErrInvalidInput("title", "转录标题不能为空")
	}
	if strings.TrimSpace(in.SourceMediaURL) == "" {
		return nil, "", audio.ErrInvalidInput("source_media_url", "请提供待转录音视频文件地址")
	}
	id, err := s.newID("tr_")
	if err != nil {
		return nil, "", err
	}
	lang := strings.TrimSpace(in.Language)
	if lang == "" {
		lang = "zh-CN"
	}
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	hotwords := in.Hotwords
	if hotwords == nil {
		hotwords = []string{}
	}
	now := s.now()
	if s.dispatcher == nil {
		return nil, "", audio.NewError(503, "provider_not_ready", "语音识别未配置")
	}
	idem, err := s.newID("asr_")
	if err != nil {
		return nil, "", err
	}
	tid, dErr := s.dispatcher.DispatchTask(ctx, actor, TaskDispatchRequest{
		IdempotencyKey: idem,
		WorkspaceID:    wsID,
		SlotCode:       "audio.asr_transcribe",
		Prompt:         in.Title,
		Extra: map[string]any{
			"transcript_id":       id,
			"source_media_url":    strings.TrimSpace(in.SourceMediaURL),
			"language":            lang,
			"hotwords":            hotwords,
			"diarization_enabled": in.DiarizationEnabled,
		},
	})
	if dErr != nil {
		return nil, "", dErr
	}
	if tid == "" {
		return nil, "", audio.NewError(503, "dispatch_failed", "转写任务未创建")
	}
	created, err := s.store.CreateTranscript(ctx, audio.Transcript{
		ID:                 id,
		WorkspaceID:        wsID,
		OwnerUserID:        actor.UserID,
		Title:              strings.TrimSpace(in.Title),
		SourceMediaURL:     strings.TrimSpace(in.SourceMediaURL),
		Language:           lang,
		Hotwords:           hotwords,
		DiarizationEnabled: in.DiarizationEnabled,
		Segments:           []audio.TranscriptSegment{},
		TaskID:             tid,
		Status:             "queued",
		CreatedAt:          now,
		UpdatedAt:          now,
	})
	return created, tid, err
}

func (s *Service) UpdateTranscriptSegments(ctx context.Context, actor iam.SubjectContext, transcriptID string, segs []audio.TranscriptSegment) (*audio.Transcript, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	if err := audio.ValidateTranscriptSegments(segs); err != nil {
		return nil, err
	}
	return s.store.UpdateTranscriptSegments(ctx, transcriptID, segs)
}

func (s *Service) ExportSubtitles(ctx context.Context, actor iam.SubjectContext, transcriptID, format string) (string, string, error) {
	if err := requireRead(actor); err != nil {
		return "", "", err
	}
	tr, err := s.store.GetTranscript(ctx, transcriptID)
	if err != nil {
		return "", "", err
	}
	if tr.Status != "ready" || len(tr.Segments) == 0 {
		return "", "", audio.ErrInvalidInput("segments", "没有可导出的字幕")
	}
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "srt":
		return audio.FormatSRT(tr.Segments), "text/plain; charset=utf-8", nil
	case "vtt":
		return audio.FormatVTT(tr.Segments), "text/vtt; charset=utf-8", nil
	default:
		return "", "", audio.ErrInvalidInput("format", "字幕导出格式仅支持 srt 或 vtt")
	}
}

// --- BGM & Sound Effects (SFX) Generation ---

func (s *Service) GenerateSoundFX(ctx context.Context, actor iam.SubjectContext, in GenerateSoundFXInput) (string, error) {
	if err := requireWrite(actor); err != nil {
		return "", err
	}
	if s.dispatcher == nil {
		return "", audio.NewError(503, "provider_not_ready", "任务调度网关未就绪")
	}
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" {
		return "", audio.ErrInvalidInput("prompt", "请描述期望生成的背景音乐或音效场景")
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "bgm"
	}
	if kind != "bgm" && kind != "sfx" {
		return "", audio.ErrInvalidInput("kind", "生成类型仅支持 bgm 或 sfx")
	}
	dur := in.DurationSec
	if dur <= 0 {
		dur = 5
	}
	if dur < 2 || dur > 30 {
		return "", audio.ErrInvalidInput("duration_sec", "音频时长需在 2 至 30 秒之间")
	}
	wsID := strings.TrimSpace(in.WorkspaceID)
	if wsID == "" {
		wsID = "ws_default"
	}
	style := strings.TrimSpace(in.Style)
	if style == "" {
		style = "ambient"
	}
	idem, err := s.newID("sfx_")
	if err != nil {
		return "", err
	}
	return s.dispatcher.DispatchTask(ctx, actor, TaskDispatchRequest{
		IdempotencyKey: idem,
		WorkspaceID:    wsID,
		SlotCode:       "audio.sfx_generate",
		Prompt:         prompt,
		Extra: map[string]any{
			"kind":         kind,
			"style":        style,
			"duration_sec": dur,
		},
	})
}
