package editorapp

import (
	"bytes"
	"context"
	"io"
	"os"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/mediaengine/jianying"
)

type fakeEditorBlob struct {
	objects map[string][]byte
}

func (f fakeEditorBlob) GetStream(_ context.Context, key string) (io.ReadCloser, error) {
	b, ok := f.objects[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

type memEditorStore struct {
	projects map[string]editor.Project
}

func newMemEditorStore() *memEditorStore {
	return &memEditorStore{projects: make(map[string]editor.Project)}
}

func (m *memEditorStore) ListProjects(_ context.Context, wsID string) ([]editor.Project, error) {
	var out []editor.Project
	for _, p := range m.projects {
		if p.WorkspaceID == wsID {
			out = append(out, p)
		}
	}
	return out, nil
}

func (m *memEditorStore) GetProject(_ context.Context, id string) (*editor.Project, error) {
	p, ok := m.projects[id]
	if !ok {
		return nil, editor.ErrNotFound("剪辑项目不存在")
	}
	return &p, nil
}

func (m *memEditorStore) CreateProject(_ context.Context, p editor.Project) (*editor.Project, error) {
	m.projects[p.ID] = p
	return &p, nil
}

func (m *memEditorStore) UpdateProject(_ context.Context, p editor.Project) (*editor.Project, error) {
	m.projects[p.ID] = p
	return &p, nil
}

func (m *memEditorStore) DeleteProject(_ context.Context, projectID string) error {
	if _, ok := m.projects[projectID]; !ok {
		return editor.ErrNotFound("剪辑项目不存在")
	}
	delete(m.projects, projectID)
	return nil
}

type testRenderDispatcher struct{}

func (testRenderDispatcher) DispatchRenderTask(_ context.Context, _ iam.SubjectContext, req RenderDispatchRequest) (string, error) {
	if proj, ok := req.Extra["project"].(editor.Project); !ok || len(proj.Tracks) != 4 || req.Extra["subtitles"] != "embedded" {
		return "", editor.ErrValidation("project", "缺少导出时的轨道")
	}
	return "render_task", nil
}

func TestImportFromDramaRenderAndExportJianYing(t *testing.T) {
	store := newMemEditorStore()
	blob := fakeEditorBlob{
		objects: map[string][]byte{
			"outputs/ws_demo/s1.mp4": {0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 1, 2, 3},
			"outputs/ws_demo/s2.mp4": {0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 4, 5, 6},
			"outputs/ws_demo/v1.wav": []byte("RIFF\x24\x00\x00\x00WAVEfmt audio1234"),
		},
	}
	svc := NewService(store, jianying.NewBuilderWithBlob(blob), testRenderDispatcher{}, nil)
	ctx := context.Background()
	actor := iam.SubjectContext{
		UserID:        "u1",
		PrimaryDeptID: "d1",
		Access: iam.EffectiveAccess{
			MaxDataScope: iam.ScopeDept,
			PermissionSet: map[string]bool{
				PermissionWorkspaceRead:  true,
				PermissionWorkspaceWrite: true,
			},
		},
	}
	noWrite := iam.SubjectContext{
		UserID:        "u_ro",
		PrimaryDeptID: "d1",
		Access: iam.EffectiveAccess{
			MaxDataScope:  iam.ScopeDept,
			PermissionSet: map[string]bool{PermissionWorkspaceRead: true},
		},
	}
	if _, err := svc.CreateProject(ctx, noWrite, CreateProjectInput{WorkspaceID: "ws_demo", Title: "RO"}); err == nil {
		t.Fatal("expected read-only user to be blocked on CreateProject")
	}

	proj, err := svc.ImportFromDrama(ctx, actor, "ws_demo", "量子黎明 · 第1集", []DramaClipImport{
		{ShotID: "sh1", Title: "镜头1", MediaURL: "/api/v1/media/outputs/ws_demo/s1.mp4", DurationMS: 3000, Dialogue: "开机自检完成。", VoiceID: "voice_corp_narrator", VoiceAudioURL: "/api/v1/media/outputs/ws_demo/v1.wav"},
		{ShotID: "sh2", Title: "镜头2", MediaURL: "/api/v1/media/outputs/ws_demo/s2.mp4", DurationMS: 3000},
	})
	if err != nil {
		t.Fatalf("ImportFromDrama failed: %v", err)
	}
	if len(proj.Tracks) != 4 || editor.ComputeTotalDurationMS(*proj) != 6000 {
		t.Fatalf("unexpected imported project tracks/duration: %+v dur=%d", proj.Tracks, editor.ComputeTotalDurationMS(*proj))
	}
	if proj.Tracks[0].Clips[0].Volume != 0 {
		t.Fatalf("expected video clip with voiceover muted (volume=0), got %v", proj.Tracks[0].Clips[0].Volume)
	}
	if proj.Tracks[0].Clips[1].Volume != 1 {
		t.Fatalf("expected video clip without voiceover to stay volume=1, got %v", proj.Tracks[0].Clips[1].Volume)
	}

	portrait, err := svc.ImportFromDrama(ctx, actor, "ws_demo", "竖屏剧", []DramaClipImport{
		{ShotID: "p1", Title: "竖屏镜", MediaURL: "/api/v1/media/outputs/ws_demo/s1.mp4", DurationMS: 5000, AspectRatio: "9:16"},
	})
	if err != nil || portrait.Width != 1080 || portrait.Height != 1920 {
		t.Fatalf("expected 9:16 import to create 1080x1920 project, got %dx%d err=%v", portrait.Width, portrait.Height, err)
	}

	taskID, updated, err := svc.TriggerRenderMP4(ctx, actor, proj.ID, "embedded")
	if err != nil || taskID == "" || updated.LastRenderURL != "" {
		t.Fatalf("TriggerRenderMP4 failed: err=%v task=%q renderURL=%q", err, taskID, updated.LastRenderURL)
	}

	filename, rawZip, err := svc.ExportJianYingDraft(ctx, actor, proj.ID)
	if err != nil || filename == "" {
		t.Fatalf("ExportJianYingDraft failed: %v", err)
	}
	if err := jianying.ValidateDraftZip(rawZip, *updated); err != nil {
		t.Fatalf("exported draft validation failed: %v", err)
	}
}

func TestRoughCutProtectsDialogueAndShiftsTracksTogether(t *testing.T) {
	p := editor.Project{Tracks: []editor.TimelineTrack{
		{Kind: editor.TrackVideo, Clips: []editor.TimelineClip{
			{ID: "one", MediaURL: "one.mp4", DurationMS: 4000, TrimOutMS: 4000},
			{ID: "two", MediaURL: "two.mp4", StartMS: 4000, DurationMS: 3000, TrimOutMS: 3000},
		}},
		{Kind: editor.TrackSubtitle, Clips: []editor.TimelineClip{
			{ID: "dialogue", StartMS: 4000, DurationMS: 3000, Text: "Keep this"},
		}},
	}}
	changes := []RoughCutChange{{ClipID: "one", EndTrimMS: 500}, {ClipID: "two", EndTrimMS: 500, FadeMS: 200}}
	if !applyRoughCut(&p, changes) {
		t.Fatal("expected a rough cut")
	}
	first, second := p.Tracks[0].Clips[0], p.Tracks[0].Clips[1]
	subtitle := p.Tracks[1].Clips[0]
	if first.DurationMS != 3500 || first.TrimOutMS != 3500 || second.StartMS != 3500 || subtitle.StartMS != 3500 ||
		second.DurationMS != 3000 || second.Transition == nil || second.Transition.Kind != "fade_black" {
		t.Fatalf("unexpected edit: first=%+v second=%+v subtitle=%+v", first, second, subtitle)
	}
}

func TestApplyDramaMediaFillsOriginalProject(t *testing.T) {
	ctx := context.Background()
	actor := iam.SubjectContext{UserID: "u1", Access: iam.EffectiveAccess{
		IsSuperAdmin: true,
		PermissionSet: map[string]bool{
			PermissionWorkspaceRead: true, PermissionWorkspaceWrite: true,
		},
	}}
	service := NewService(newMemEditorStore(), nil, nil, nil)
	project, err := service.ImportFromDrama(ctx, actor, "ws_demo", "Episode", []DramaClipImport{
		{ShotID: "shot_a_part", Title: "A", Dialogue: "Keep the subtitle", DurationMS: 4000},
		{ShotID: "shot_b", Title: "B", MediaURL: "https://example.test/manual.mp4", DurationMS: 4000},
	})
	if err != nil {
		t.Fatal(err)
	}
	clip := &project.Tracks[0].Clips[0]
	clip.Label, clip.TrimInMS, clip.TrimOutMS, clip.DurationMS = "Edited label", 1000, 4000, 3000
	if _, err := service.UpdateProject(ctx, actor, project.ID, UpdateProjectInput{Tracks: project.Tracks}); err != nil {
		t.Fatal(err)
	}
	clips := []DramaClipImport{
		{ShotID: "shot_b", HasVideo: true, MediaURL: "https://example.test/do-not-overwrite.mp4"},
		{ShotID: "shot_a_part", HasVideo: true, MediaURL: "https://example.test/a.mp4"},
	}
	if err := service.ApplyDramaMedia(ctx, actor, "ws_other", project.ID, clips); err == nil {
		t.Fatal("must reject an update from a different workspace")
	}
	if err := service.ApplyDramaMedia(ctx, actor, "ws_demo", project.ID, []DramaClipImport{{ShotID: "other_shot"}}); err == nil {
		t.Fatal("must reject an update from an unrelated episode")
	}
	for range 2 {
		if err := service.ApplyDramaMedia(ctx, actor, "ws_demo", project.ID, clips); err != nil {
			t.Fatal(err)
		}
	}
	got, err := service.GetProject(ctx, actor, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	first, second := got.Tracks[0].Clips[0], got.Tracks[0].Clips[1]
	if first.MediaURL != clips[1].MediaURL || first.Label != "Edited label" ||
		first.TrimInMS != 1000 || first.DurationMS != 3000 || second.StartMS != 4000 ||
		second.MediaURL != "https://example.test/manual.mp4" || got.Tracks[3].Clips[0].Text != "Keep the subtitle" {
		t.Fatalf("unexpected timeline after update: %+v", got.Tracks)
	}
	// Replacing still-image media with generated video & backfilling missing voice audio.
	stillProj, err := service.ImportFromDrama(ctx, actor, "ws_demo", "Still Episode", []DramaClipImport{
		{ShotID: "shot_still", Title: "Still Shot", MediaURL: "/api/v1/media/outputs/ws_demo/still.png", Dialogue: "Hello", DurationMS: 5000},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyDramaMedia(ctx, actor, "ws_demo", stillProj.ID, []DramaClipImport{
		{ShotID: "shot_still", Title: "Still Shot", HasVideo: true, MediaURL: "/api/v1/media/outputs/ws_demo/video.mp4", VoiceAudioURL: "/api/v1/media/outputs/ws_demo/vo.mp3", Dialogue: "Hello"},
	}); err != nil {
		t.Fatal(err)
	}
	upgraded, _ := service.GetProject(ctx, actor, stillProj.ID)
	if upgraded.Tracks[0].Clips[0].MediaURL != "/api/v1/media/outputs/ws_demo/video.mp4" || len(upgraded.Tracks[1].Clips) != 1 || upgraded.Tracks[0].Clips[0].Volume != 0 {
		t.Fatalf("expected still image upgraded to video, muted, and voice backfilled, got %+v", upgraded.Tracks)
	}
	readOnly := iam.SubjectContext{UserID: "u_ro", Access: iam.EffectiveAccess{
		PermissionSet: map[string]bool{PermissionWorkspaceRead: true},
	}}
	if err := service.DeleteProject(ctx, readOnly, project.ID); err == nil {
		t.Fatal("read-only actor should not delete editor project")
	}
	if err := service.DeleteProject(ctx, actor, project.ID); err != nil {
		t.Fatalf("DeleteProject failed: %v", err)
	}
	if _, err := service.GetProject(ctx, actor, project.ID); err == nil {
		t.Fatal("expected deleted project to return not found")
	}
}
