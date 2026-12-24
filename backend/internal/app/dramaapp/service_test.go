package dramaapp

import (
	"context"
	"errors"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/drama"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type memDramaStore struct {
	series   map[string]drama.Series
	assets   map[string]map[string]drama.BibleAsset
	episodes map[string]drama.Episode
	shots    map[string]map[string]drama.Shot
	runs     []drama.GenerationRun
}

func newMemDramaStore() *memDramaStore {
	return &memDramaStore{
		series:   make(map[string]drama.Series),
		assets:   make(map[string]map[string]drama.BibleAsset),
		episodes: make(map[string]drama.Episode),
		shots:    make(map[string]map[string]drama.Shot),
	}
}

func (m *memDramaStore) ListSeries(_ context.Context, wsID string) ([]drama.Series, error) {
	var out []drama.Series
	for _, s := range m.series {
		if s.WorkspaceID == wsID {
			out = append(out, s)
		}
	}
	return out, nil
}
func (m *memDramaStore) GetSeries(_ context.Context, id string) (*drama.Series, error) {
	s, ok := m.series[id]
	if !ok {
		return nil, drama.ErrNotFound("系列不存在")
	}
	return &s, nil
}
func (m *memDramaStore) CreateSeries(_ context.Context, s drama.Series) (*drama.Series, error) {
	m.series[s.ID] = s
	return &s, nil
}
func (m *memDramaStore) UpdateSeries(_ context.Context, s drama.Series) (*drama.Series, error) {
	if _, ok := m.series[s.ID]; !ok {
		return nil, drama.ErrNotFound("系列不存在")
	}
	m.series[s.ID] = s
	return &s, nil
}
func (m *memDramaStore) ListAssets(_ context.Context, seriesID string) ([]drama.BibleAsset, error) {
	var out []drama.BibleAsset
	for _, a := range m.assets[seriesID] {
		out = append(out, a)
	}
	return out, nil
}
func (m *memDramaStore) GetAsset(_ context.Context, seriesID, assetID string) (*drama.BibleAsset, error) {
	a, ok := m.assets[seriesID][assetID]
	if !ok {
		return nil, drama.ErrNotFound("资产不存在")
	}
	return &a, nil
}
func (m *memDramaStore) UpsertAsset(_ context.Context, a drama.BibleAsset) (*drama.BibleAsset, error) {
	if m.assets[a.SeriesID] == nil {
		m.assets[a.SeriesID] = make(map[string]drama.BibleAsset)
	}
	m.assets[a.SeriesID][a.ID] = a
	return &a, nil
}
func (m *memDramaStore) ListEpisodes(_ context.Context, seriesID string) ([]drama.Episode, error) {
	var out []drama.Episode
	for _, ep := range m.episodes {
		if ep.SeriesID == seriesID {
			out = append(out, ep)
		}
	}
	return out, nil
}
func (m *memDramaStore) GetEpisode(_ context.Context, episodeID string) (*drama.Episode, error) {
	ep, ok := m.episodes[episodeID]
	if !ok {
		return nil, drama.ErrNotFound("分集不存在")
	}
	return &ep, nil
}
func (m *memDramaStore) CreateEpisode(_ context.Context, ep drama.Episode) (*drama.Episode, error) {
	m.episodes[ep.ID] = ep
	return &ep, nil
}
func (m *memDramaStore) DeleteSeries(_ context.Context, seriesID string) error {
	delete(m.series, seriesID)
	delete(m.assets, seriesID)
	for id, ep := range m.episodes {
		if ep.SeriesID == seriesID {
			delete(m.episodes, id)
			delete(m.shots, id)
		}
	}
	return nil
}
func (m *memDramaStore) DeleteAsset(_ context.Context, seriesID, assetID string) error {
	if m.assets[seriesID] != nil {
		delete(m.assets[seriesID], assetID)
	}
	return nil
}
func (m *memDramaStore) DeleteEpisode(_ context.Context, episodeID string) error {
	delete(m.episodes, episodeID)
	delete(m.shots, episodeID)
	return nil
}
func (m *memDramaStore) DeleteShot(_ context.Context, episodeID, shotID string) error {
	if m.shots[episodeID] != nil {
		delete(m.shots[episodeID], shotID)
	}
	return nil
}
func (m *memDramaStore) CreateGenerationRun(_ context.Context, run drama.GenerationRun) (*drama.GenerationRun, error) {
	m.runs = append([]drama.GenerationRun{run}, m.runs...)
	return &run, nil
}
func (m *memDramaStore) UpdateGenerationRun(_ context.Context, run drama.GenerationRun) error {
	for i := range m.runs {
		if m.runs[i].ID == run.ID {
			m.runs[i] = run
			return nil
		}
	}
	return nil
}
func (m *memDramaStore) ListGenerationRuns(_ context.Context, seriesID string, _ int) ([]drama.GenerationRun, error) {
	var out []drama.GenerationRun
	for _, r := range m.runs {
		if r.SeriesID == seriesID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memDramaStore) ListShots(_ context.Context, episodeID string) ([]drama.Shot, error) {
	var out []drama.Shot
	for _, sh := range m.shots[episodeID] {
		out = append(out, sh)
	}
	return out, nil
}
func (m *memDramaStore) GetShot(_ context.Context, episodeID, shotID string) (*drama.Shot, error) {
	sh, ok := m.shots[episodeID][shotID]
	if !ok {
		return nil, drama.ErrNotFound("分镜不存在")
	}
	return &sh, nil
}
func (m *memDramaStore) UpsertShot(_ context.Context, sh drama.Shot) (*drama.Shot, error) {
	if m.shots[sh.EpisodeID] == nil {
		m.shots[sh.EpisodeID] = make(map[string]drama.Shot)
	}
	m.shots[sh.EpisodeID][sh.ID] = sh
	return &sh, nil
}

type fakeEditorPusher struct{ pushed int }

type fakeBibleGenerator struct {
	ScriptGenerator
	input BibleDraftRequest
}

func (f *fakeBibleGenerator) GenerateBibleDraft(_ context.Context, _ iam.SubjectContext, _ string, in BibleDraftRequest) (*BibleDraft, error) {
	f.input = in
	return &BibleDraft{WorldSetting: "replacement", StyleGuide: "blue light", Assets: []GeneratedAssetSpec{
		{Kind: drama.AssetCharacter, Name: " LIN ", Description: "replacement"},
		{Kind: drama.AssetScene, Name: "Lighthouse", Description: "On a cliff", VoiceID: "invented_voice"},
		{Kind: drama.AssetScene, Name: "lighthouse", Description: "duplicate"},
	}}, nil
}

func TestDraftStoryBibleUsesEpisodeAndPreservesLockedSettings(t *testing.T) {
	ctx := context.Background()
	actor := iam.SubjectContext{UserID: "u1", Access: iam.EffectiveAccess{
		IsSuperAdmin:  true,
		PermissionSet: map[string]bool{PermissionWorkspaceRead: true, PermissionWorkspaceWrite: true},
	}}
	service := NewService(newMemDramaStore(), nil, nil, nil)
	model := &fakeBibleGenerator{}
	service.SetScriptGenerator(model)
	series, err := service.CreateSeries(ctx, actor, CreateSeriesInput{WorkspaceID: "ws_1", Title: "Island", WorldSetting: "Original setting"})
	if err != nil {
		t.Fatal(err)
	}
	episode, err := service.CreateEpisode(ctx, actor, series.ID, CreateEpisodeInput{EpisodeNumber: 1, Title: "Arrival", ScriptText: "Lin: The light is on."})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpsertAsset(ctx, actor, series.ID, UpsertAssetInput{Kind: drama.AssetCharacter, Name: "Lin", Description: "locked"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.DraftStoryBible(ctx, actor, series.ID, BibleDraftInput{EpisodeID: "another_episode"}); err == nil {
		t.Fatal("must reject an episode from outside the series")
	}
	draft, err := service.DraftStoryBible(ctx, actor, series.ID, BibleDraftInput{EpisodeID: episode.ID})
	if err != nil {
		t.Fatal(err)
	}
	if model.input.Script != episode.ScriptText || len(model.input.Assets) != 1 ||
		draft.WorldSetting != "" || draft.StyleGuide != "blue light" || len(draft.Assets) != 1 ||
		draft.Assets[0].Name != "Lighthouse" || draft.Assets[0].VoiceID != "" {
		t.Fatalf("unexpected setting draft: %+v, input: %+v", draft, model.input)
	}
	detail, err := service.GetSeriesDetail(ctx, actor, series.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Series.WorldSetting != "Original setting" || detail.Series.StyleGuide != "" || len(detail.Assets) != 1 ||
		detail.Assets[0].LockedVer != 1 || detail.Assets[0].Description != "locked" {
		t.Fatalf("draft generation changed stored settings: %+v", detail)
	}
}

func (f *fakeEditorPusher) ImportDramaEpisode(_ context.Context, _ iam.SubjectContext, _ string, _ string, clips []drama.PushTimelineClip) (string, error) {
	f.pushed = len(clips)
	return "ed_proj_1", nil
}

func TestContinuityBlocksStaleAssetAndPushesCleanEpisode(t *testing.T) {
	store := newMemDramaStore()
	editor := &fakeEditorPusher{}
	svc := NewService(store, nil, editor, nil)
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

	outsider := iam.SubjectContext{
		UserID:        "u_other",
		PrimaryDeptID: "d_other",
		Access: iam.EffectiveAccess{
			MaxDataScope: iam.ScopeDept,
			PermissionSet: map[string]bool{
				PermissionWorkspaceRead: true,
			},
		},
	}

	ser, err := svc.CreateSeries(ctx, actor, CreateSeriesInput{WorkspaceID: "ws_1", Title: "量子黎明"})
	if err != nil {
		t.Fatalf("CreateSeries failed: %v", err)
	}
	if _, err := svc.GetSeriesDetail(ctx, outsider, ser.ID); err == nil {
		t.Fatal("expected cross-dept read to be rejected with 403")
	}
	charAsset, err := svc.UpsertAsset(ctx, actor, ser.ID, UpsertAssetInput{
		Kind:    drama.AssetCharacter,
		Name:    "林岚",
		VoiceID: "voice_corp_narrator",
	})
	if err != nil {
		t.Fatalf("UpsertAsset v1 failed: %v", err)
	}
	ep, err := svc.CreateEpisode(ctx, actor, ser.ID, CreateEpisodeInput{
		EpisodeNumber: 1,
		Title:         "第1集",
		ScriptText:    "林岚：启动主核心。",
	})
	if err != nil {
		t.Fatalf("CreateEpisode failed: %v", err)
	}
	shot, err := svc.UpsertShot(ctx, actor, ep.ID, UpsertShotInput{
		SequenceNo:        1,
		SourceParagraphID: "para_1",
		Title:             "启动镜头",
		TenElements: drama.TenElements{
			ShotSize:      "中近景",
			SubjectAction: "林岚按下控制台",
			Dialogue:      "启动主核心。",
			DurationSec:   4,
			AspectRatio:   "16:9",
		},
		PinnedAssets: []drama.AssetPinRef{
			{AssetID: charAsset.ID, AssetKind: drama.AssetCharacter, PinnedVersion: 1, VoiceID: "voice_corp_narrator"},
		},
	})
	if err != nil {
		t.Fatalf("UpsertShot failed: %v", err)
	}

	// Bump asset version to v2 -> shot still pinned to v1 -> push must fail with continuity conflict!
	_, err = svc.UpsertAsset(ctx, actor, ser.ID, UpsertAssetInput{
		ID:      charAsset.ID,
		Kind:    drama.AssetCharacter,
		Name:    "林岚",
		VoiceID: "voice_corp_narrator",
	})
	if err != nil {
		t.Fatalf("UpsertAsset v2 failed: %v", err)
	}
	if _, _, err := svc.PushEpisodeToEditor(ctx, actor, ep.ID); err == nil {
		t.Fatal("expected continuity conflict before updating pinned version")
	} else {
		var dErr *drama.Error
		if !errors.As(err, &dErr) || dErr.Code != "continuity_conflict" {
			t.Fatalf("expected continuity_conflict, got %v", err)
		}
	}

	// Update shot pin to v2 via one-click continuity repair -> push succeeds
	repairRes, err := svc.RepairEpisodeContinuity(ctx, actor, ep.ID, RepairContinuityInput{
		ShotID:  shot.ID,
		AssetID: charAsset.ID,
	})
	if err != nil {
		t.Fatalf("RepairEpisodeContinuity failed: %v", err)
	}
	if repairRes.FixedCount != 1 || len(repairRes.RemainingConflicts) != 0 {
		t.Fatalf("expected 1 repair and 0 remaining conflicts, got %+v", repairRes)
	}
	projID, count, err := svc.PushEpisodeToEditor(ctx, actor, ep.ID)
	if err != nil || projID != "ed_proj_1" || count != 1 || editor.pushed != 1 {
		t.Fatalf("expected clean push to editor, got proj=%q count=%d err=%v", projID, count, err)
	}
}

func TestGenerateEpisodeFromSceneAndStoryboard(t *testing.T) {
	store := newMemDramaStore()
	editor := &fakeEditorPusher{}
	svc := NewService(store, nil, editor, nil)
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

	ser, err := svc.CreateSeries(ctx, actor, CreateSeriesInput{WorkspaceID: "ws_1", Title: "星港迷航"})
	if err != nil {
		t.Fatalf("CreateSeries failed: %v", err)
	}

	genRes, err := svc.GenerateEpisodeFromScene(ctx, actor, ser.ID, GenerateFromSceneInput{
		SceneIdea:      "空间站深夜能源异常警报",
		Genre:          "赛博科幻",
		TargetShots:    4,
		AutoStoryboard: true,
	})
	if err != nil {
		t.Fatalf("GenerateEpisodeFromScene failed: %v", err)
	}
	if len(genRes.Episode.Paragraphs) == 0 || len(genRes.Assets) < 2 || len(genRes.Shots) == 0 {
		t.Fatalf("expected paragraphs, assets, and shots, got ep=%d assets=%d shots=%d", len(genRes.Episode.Paragraphs), len(genRes.Assets), len(genRes.Shots))
	}

	sbRes, err := svc.GenerateStoryboardFromEpisode(ctx, actor, genRes.Episode.ID)
	if err != nil || len(sbRes.Shots) == 0 {
		t.Fatalf("expected generated storyboard shots, got len=%d err=%v", len(sbRes.Shots), err)
	}

	world := "2099 近地轨道工业风格"
	guide := "低饱和光学暗房，冷暖对比"
	updatedSer, err := svc.UpdateSeries(ctx, actor, ser.ID, UpdateSeriesInput{
		WorldSetting: &world,
		StyleGuide:   &guide,
	})
	if err != nil || updatedSer.WorldSetting != world || updatedSer.StyleGuide != guide {
		t.Fatalf("UpdateSeries failed: ser=%+v err=%v", updatedSer, err)
	}

	_, imgShot, err := svc.GenerateShotCandidate(ctx, actor, genRes.Episode.ID, sbRes.Shots[0].ID, "", "image")
	if err != nil || imgShot.Candidates[len(imgShot.Candidates)-1].SlotCode != "drama.shot_image" {
		t.Fatalf("expected drama.shot_image candidate, got %+v err=%v", imgShot, err)
	}
	_, vidShot, err := svc.GenerateShotCandidate(ctx, actor, genRes.Episode.ID, sbRes.Shots[0].ID, "", "video")
	if err != nil || vidShot.Candidates[len(vidShot.Candidates)-1].SlotCode != "drama.shot_video" {
		t.Fatalf("expected drama.shot_video candidate, got %+v err=%v", vidShot, err)
	}
	for _, c := range vidShot.Candidates {
		if c.MediaURL != "" || c.Status != "queued" || c.Selected {
			t.Fatalf("expected queued candidate without placeholder URL or premature selection, got %+v", c)
		}
	}
	runs, err := svc.ListGenerationRuns(ctx, actor, ser.ID)
	if err != nil || len(runs) != 2 || runs[0].Status != "succeeded" {
		t.Fatalf("expected 2 succeeded generation runs, got %+v err=%v", runs, err)
	}
}

type fakeDramaTaskReader struct {
	snaps map[string]*TaskStatusSnapshot
}

func (f fakeDramaTaskReader) GetTaskStatus(_ context.Context, _ iam.SubjectContext, _ string, taskID string) (*TaskStatusSnapshot, error) {
	return f.snaps[taskID], nil
}

func TestDramaCandidateReconcileSelectAndDeletes(t *testing.T) {
	store := newMemDramaStore()
	editor := &fakeEditorPusher{}
	svc := NewService(store, nil, editor, nil)
	ctx := context.Background()
	actor := iam.SubjectContext{
		UserID:        "u1",
		PrimaryDeptID: "d1",
		Access: iam.EffectiveAccess{
			MaxDataScope:  iam.ScopeDept,
			PermissionSet: map[string]bool{PermissionWorkspaceRead: true, PermissionWorkspaceWrite: true},
		},
	}

	ser, _ := svc.CreateSeries(ctx, actor, CreateSeriesInput{WorkspaceID: "ws_1", Title: "删除与候选测试"})
	ast, _ := svc.UpsertAsset(ctx, actor, ser.ID, UpsertAssetInput{Kind: drama.AssetCharacter, Name: "主角"})
	ep, _ := svc.CreateEpisode(ctx, actor, ser.ID, CreateEpisodeInput{EpisodeNumber: 1, Title: "第1集", ScriptText: "主角：出发。"})
	sh, _ := svc.UpsertShot(ctx, actor, ep.ID, UpsertShotInput{
		Title:        "镜头1",
		TenElements:  drama.TenElements{SubjectAction: "出发", DurationSec: 4, AspectRatio: "16:9"},
		PinnedAssets: []drama.AssetPinRef{{AssetID: ast.ID, AssetKind: drama.AssetCharacter, PinnedVersion: 1}},
	})
	taskID, queuedShot, err := svc.GenerateShotCandidate(ctx, actor, ep.ID, sh.ID, "", "image")
	if err != nil {
		t.Fatalf("GenerateShotCandidate failed: %v", err)
	}
	candID := queuedShot.Candidates[0].ID

	// Cannot select queued candidate before completion
	if _, err := svc.SelectShotCandidate(ctx, actor, ep.ID, sh.ID, candID); err == nil {
		t.Fatal("expected error selecting unfinished candidate")
	}

	// Reconcile completion via ListShots -> then select
	svc.SetTaskStatusReader(fakeDramaTaskReader{
		snaps: map[string]*TaskStatusSnapshot{
			taskID: {TaskID: taskID, Status: "succeeded", MediaURL: "/api/v1/media/outputs/ws_1/cand.png", ModelCode: "img-v1"},
		},
	})
	listed, err := svc.ListShots(ctx, actor, ep.ID)
	if err != nil || len(listed) != 1 || listed[0].Candidates[0].Status != "succeeded" {
		t.Fatalf("expected reconciled succeeded candidate, got %+v err=%v", listed, err)
	}
	selected, err := svc.SelectShotCandidate(ctx, actor, ep.ID, sh.ID, candID)
	if err != nil || selected.SelectedCandidateID != candID || !selected.Candidates[0].Selected {
		t.Fatalf("expected candidate selected, got %+v err=%v", selected, err)
	}

	// Deleting asset removes dangling pins on shots
	if err := svc.DeleteAsset(ctx, actor, ser.ID, ast.ID); err != nil {
		t.Fatalf("DeleteAsset failed: %v", err)
	}
	afterAssetDel, _ := svc.ListShots(ctx, actor, ep.ID)
	if len(afterAssetDel[0].PinnedAssets) != 0 {
		t.Fatalf("expected shot pinned asset cleaned up after asset delete, got %+v", afterAssetDel[0].PinnedAssets)
	}
	if err := svc.DeleteShot(ctx, actor, ep.ID, sh.ID); err != nil {
		t.Fatalf("DeleteShot failed: %v", err)
	}
	if err := svc.DeleteEpisode(ctx, actor, ep.ID); err != nil {
		t.Fatalf("DeleteEpisode failed: %v", err)
	}
	if err := svc.DeleteSeries(ctx, actor, ser.ID); err != nil {
		t.Fatalf("DeleteSeries failed: %v", err)
	}
}

type fakeSequelScriptGen struct {
	lastReq GenerateScriptRequest
	res     *GeneratedScriptResult
}

func (f *fakeSequelScriptGen) GenerateScript(_ context.Context, req GenerateScriptRequest) (*GeneratedScriptResult, error) {
	f.lastReq = req
	return f.res, nil
}

func (f *fakeSequelScriptGen) GenerateStoryboard(_ context.Context, _ GenerateStoryboardRequest) (*GenerateStoryboardResult, error) {
	return &GenerateStoryboardResult{EngineSource: "fake"}, nil
}

type seqDramaIDGen struct{ n int }

func (g *seqDramaIDGen) NewToken() (string, error) {
	g.n++
	return "tok" + string(rune('0'+g.n%10)) + string(rune('a'+(g.n/10)%26)), nil
}

func TestGenerateEpisodePreservesAssetsAndPinsAllMentionedCharacters(t *testing.T) {
	store := newMemDramaStore()
	svc := NewService(store, nil, &fakeEditorPusher{}, &seqDramaIDGen{})
	ctx := context.Background()
	actor := iam.SubjectContext{
		UserID:        "u1",
		PrimaryDeptID: "d1",
		Access: iam.EffectiveAccess{
			MaxDataScope:  iam.ScopeDept,
			PermissionSet: map[string]bool{PermissionWorkspaceRead: true, PermissionWorkspaceWrite: true},
		},
	}

	ser, _ := svc.CreateSeries(ctx, actor, CreateSeriesInput{WorkspaceID: "ws_1", Title: "二十四节气·春分奇遇"})
	shen, _ := svc.UpsertAsset(ctx, actor, ser.ID, UpsertAssetInput{
		Kind:         drama.AssetCharacter,
		Name:         "沈砚",
		Description:  "北宋司天监青年官员",
		RefImageURLs: []string{"/api/v1/media/assets/shen.png"},
		VoiceID:      "voice_corp_narrator",
	})
	lin, _ := svc.UpsertAsset(ctx, actor, ser.ID, UpsertAssetInput{
		Kind:         drama.AssetCharacter,
		Name:         "林青溪",
		Description:  "北宋女画师",
		RefImageURLs: []string{"/api/v1/media/assets/lin.png"},
		VoiceID:      "voice_brand_warm",
	})
	fakeGen := &fakeSequelScriptGen{
		res: &GeneratedScriptResult{
			EpisodeTitle: "第3集 昼夜均分",
			ScriptText:   "沈砚：嵌印。\n林青溪：雨落了。",
			Assets: []GeneratedAssetSpec{
				{Kind: drama.AssetCharacter, Name: "沈砚", Description: "新覆盖描述", VoiceID: "voice_other"},
				{Kind: drama.AssetCharacter, Name: "沈砚（雨夜）", Description: "重复别名"},
			},
			Shots: []GeneratedShotSpec{
				{
					ParagraphIndex: 0,
					Title:          "合印点亮日晷",
					TenElements: drama.TenElements{
						SubjectAction: "二人携印登观星台，沈砚与林青溪合力嵌印",
						Dialogue:      "沈砚：嵌印。林青溪：雨落了。",
						DurationSec:   14,
						AspectRatio:   "16:9",
					},
				},
			},
			EngineSource: "fake_llm",
		},
	}
	svc.SetScriptGenerator(fakeGen)

	res, err := svc.GenerateEpisodeFromScene(ctx, actor, ser.ID, GenerateFromSceneInput{
		EpisodeNumber:  3,
		SceneIdea:      "昼夜均分",
		AutoStoryboard: true,
	})
	if err != nil {
		t.Fatalf("GenerateEpisodeFromScene failed: %v", err)
	}
	if len(fakeGen.lastReq.ExistingAssets) != 2 {
		t.Fatalf("expected existing assets passed to scriptGen, got %+v", fakeGen.lastReq.ExistingAssets)
	}
	detail, _ := svc.GetSeriesDetail(ctx, actor, ser.ID)
	if len(detail.Assets) != 2 {
		t.Fatalf("expected no duplicate assets created, got %d (%+v)", len(detail.Assets), detail.Assets)
	}
	gotShen, _ := store.GetAsset(ctx, ser.ID, shen.ID)
	if gotShen.LockedVer != 1 || len(gotShen.RefImageURLs) != 1 || gotShen.RefImageURLs[0] != "/api/v1/media/assets/shen.png" {
		t.Fatalf("expected existing asset Shen preserved, got %+v", gotShen)
	}
	if len(res.Shots) != 1 {
		t.Fatalf("expected 1 shot, got %d", len(res.Shots))
	}
	if res.Shots[0].TenElements.DurationSec != 10 {
		t.Fatalf("expected duration clamped from 14 to 10, got %v", res.Shots[0].TenElements.DurationSec)
	}
	pinned := map[string]bool{}
	for _, p := range res.Shots[0].PinnedAssets {
		pinned[p.AssetID] = true
	}
	if !pinned[shen.ID] || !pinned[lin.ID] {
		t.Fatalf("expected both Shen and Lin pinned on shot, got %+v", res.Shots[0].PinnedAssets)
	}
}

type capturingTaskDispatcher struct {
	lastReq TaskDispatchRequest
}

func (c *capturingTaskDispatcher) DispatchTask(_ context.Context, _ iam.SubjectContext, req TaskDispatchRequest) (string, error) {
	c.lastReq = req
	return "tsk_cap_1", nil
}

func TestEpisodeAndShotContinuityChain(t *testing.T) {
	store := newMemDramaStore()
	disp := &capturingTaskDispatcher{}
	svc := NewService(store, disp, &fakeEditorPusher{}, &seqDramaIDGen{})
	ctx := context.Background()
	actor := iam.SubjectContext{
		UserID:        "u1",
		PrimaryDeptID: "d1",
		Access: iam.EffectiveAccess{
			MaxDataScope:  iam.ScopeDept,
			PermissionSet: map[string]bool{PermissionWorkspaceRead: true, PermissionWorkspaceWrite: true},
		},
	}

	ser, _ := svc.CreateSeries(ctx, actor, CreateSeriesInput{WorkspaceID: "ws_1", Title: "春分奇遇"})
	shen, _ := svc.UpsertAsset(ctx, actor, ser.ID, UpsertAssetInput{
		Kind:        drama.AssetCharacter,
		Name:        "沈砚",
		Description: "青色圆领官袍",
		VoiceID:     "voice_corp_narrator",
	})
	ep1, _ := svc.CreateEpisode(ctx, actor, ser.ID, CreateEpisodeInput{
		EpisodeNumber: 1,
		Title:         "第1集",
		ScriptText:    "沈砚：印记消失了。",
	})
	_, _ = svc.UpsertShot(ctx, actor, ep1.ID, UpsertShotInput{
		SequenceNo:  1,
		Title:       "尾镜·星门开启",
		TenElements: drama.TenElements{SubjectAction: "沈砚推开青铜星门", Dialogue: "走！", DurationSec: 8, AspectRatio: "16:9"},
		PinnedAssets: []drama.AssetPinRef{
			{AssetID: shen.ID, AssetKind: drama.AssetCharacter, PinnedVersion: 1},
		},
		Candidates: []drama.ShotCandidate{
			{ID: "c_img1", Kind: "image", Status: "succeeded", MediaURL: "/api/v1/media/outputs/ws_1/ep1_s1.png"},
			{ID: "c_vid1", Kind: "video", Status: "succeeded", MediaURL: "/api/v1/media/outputs/ws_1/ep1_s1.mp4", LastFrameURL: "/api/v1/media/outputs/ws_1/ep1_s1-lastframe.png"},
		},
		SelectedCandidateID: "c_vid1",
	})

	fakeGen := &fakeSequelScriptGen{
		res: &GeneratedScriptResult{
			EpisodeTitle: "第2集",
			ScriptText:   "沈砚：跨入画中。",
			Shots: []GeneratedShotSpec{
				{
					ParagraphIndex: 0,
					Title:          "第2集首镜",
					TenElements:    drama.TenElements{SubjectAction: "沈砚踏入星门", Dialogue: "到了。", DurationSec: 8, AspectRatio: "16:9"},
				},
			},
			EngineSource: "fake",
		},
	}
	svc.SetScriptGenerator(fakeGen)

	res, err := svc.GenerateEpisodeFromScene(ctx, actor, ser.ID, GenerateFromSceneInput{
		EpisodeNumber:  2,
		SceneIdea:      "踏入星门",
		AutoStoryboard: true,
	})
	if err != nil {
		t.Fatalf("GenerateEpisodeFromScene failed: %v", err)
	}
	if len(fakeGen.lastReq.PreviousEpisodes) != 1 || fakeGen.lastReq.PreviousEpisodes[0].EndingShotAction != "沈砚推开青铜星门" {
		t.Fatalf("expected PreviousEpisodes ending shot passed to LLM, got %+v", fakeGen.lastReq.PreviousEpisodes)
	}

	// Episode 2 Shot 1 image should chain Episode 1 tail frame + Shen's fallback series image.
	ep2Shot1 := res.Shots[0]
	if _, _, err := svc.GenerateShotCandidate(ctx, actor, res.Episode.ID, ep2Shot1.ID, "", "image"); err != nil {
		t.Fatalf("GenerateShotCandidate image failed: %v", err)
	}
	refs, _ := disp.lastReq.Extra["reference_urls"].([]string)
	hasTail := false
	hasCharFallback := false
	for _, u := range refs {
		if u == "/api/v1/media/outputs/ws_1/ep1_s1-lastframe.png" {
			hasTail = true
		}
		if u == "/api/v1/media/outputs/ws_1/ep1_s1.png" {
			hasCharFallback = true
		}
	}
	if !hasTail || !hasCharFallback {
		t.Fatalf("expected Ep1 tail frame and character fallback ref in reference_urls, got %+v", refs)
	}

	// Episode 2 Shot 1 video (with no own image yet) should automatically use Ep1 tail frame as first_frame.
	if _, _, err := svc.GenerateShotCandidate(ctx, actor, res.Episode.ID, ep2Shot1.ID, "", "video"); err != nil {
		t.Fatalf("GenerateShotCandidate video failed: %v", err)
	}
	vRefs, _ := disp.lastReq.Extra["reference_urls"].([]string)
	if len(vRefs) != 1 || vRefs[0] != "/api/v1/media/outputs/ws_1/ep1_s1-lastframe.png" || disp.lastReq.Extra["first_frame"] != true {
		t.Fatalf("expected Ep1 tail frame used as video first_frame, got refs=%+v first_frame=%v", vRefs, disp.lastReq.Extra["first_frame"])
	}
}

func TestResolveShotVoiceIDAndPushVoiceDuration(t *testing.T) {
	assets := []drama.BibleAsset{
		{ID: "a_mom", Kind: drama.AssetCharacter, Name: "母亲", VoiceID: "voice_brand_warm"},
		{ID: "a_dad", Kind: drama.AssetCharacter, Name: "父亲", VoiceID: "voice_corp_narrator"},
		{ID: "a_lead", Kind: drama.AssetCharacter, Name: "主角林远", VoiceID: "voice_drama_lead"},
	}
	ep := &drama.Episode{
		Paragraphs: []drama.ScriptParagraph{
			{ID: "para_1", Index: 1, Speaker: "林远", Text: "今年攒了多少钱？"},
			{ID: "para_2", Index: 2, Speaker: "旁白", Text: "散席后，你爸妈坐在一边没吭声。"},
			{ID: "para_3", Index: 3, Speaker: "父亲", Text: "昨晚刚扣了200美元。"},
		},
	}

	// #5 binds Mother first, but speaker is Narrator -> must pick narrator male voice, not Mother.
	shNarrator := &drama.Shot{
		ID:                "s5",
		SourceParagraphID: "para_2",
		PinnedAssets: []drama.AssetPinRef{
			{AssetID: "a_mom", AssetKind: drama.AssetCharacter, VoiceID: "voice_brand_warm"},
			{AssetID: "a_dad", AssetKind: drama.AssetCharacter, VoiceID: "voice_corp_narrator"},
		},
	}
	if got := resolveShotVoiceID(ep, shNarrator, assets); got != "voice_corp_narrator" {
		t.Fatalf("expected narrator voice_corp_narrator, got %q", got)
	}

	// Speaker 林远 matches 主角林远 -> voice_drama_lead.
	shLead := &drama.Shot{
		ID:                "s2",
		SourceParagraphID: "para_1",
		PinnedAssets: []drama.AssetPinRef{
			{AssetID: "a_mom", AssetKind: drama.AssetCharacter, VoiceID: "voice_brand_warm"},
			{AssetID: "a_lead", AssetKind: drama.AssetCharacter, VoiceID: "voice_drama_lead"},
		},
	}
	if got := resolveShotVoiceID(ep, shLead, assets); got != "voice_drama_lead" {
		t.Fatalf("expected lead voice_drama_lead, got %q", got)
	}

	// Speaker 父亲 matches 父亲 even when Mother is pinned first.
	shDad := &drama.Shot{
		ID:                "s6",
		SourceParagraphID: "para_3",
		PinnedAssets: []drama.AssetPinRef{
			{AssetID: "a_mom", AssetKind: drama.AssetCharacter, VoiceID: "voice_brand_warm"},
			{AssetID: "a_dad", AssetKind: drama.AssetCharacter, VoiceID: "voice_corp_narrator"},
		},
	}
	if got := resolveShotVoiceID(ep, shDad, assets); got != "voice_corp_narrator" {
		t.Fatalf("expected dad voice_corp_narrator, got %q", got)
	}

	// BuildPushClips expands clip duration to match longer TTS audio (+200ms margin).
	clips := drama.BuildPushClips([]drama.Shot{
		{
			ID:          "s_long_vo",
			SequenceNo:  1,
			Title:       "长台词",
			TenElements: drama.TenElements{DurationSec: 5, Dialogue: "一段较长的旁白", AspectRatio: "9:16"},
			Candidates: []drama.ShotCandidate{
				{ID: "cv", Kind: "video", Status: "succeeded", MediaURL: "/api/v1/media/outputs/w/v.mp4"},
				{ID: "ca", Kind: "audio", Status: "succeeded", MediaURL: "/api/v1/media/outputs/w/a.mp3", DurationMS: 8300},
			},
		},
	}, assets)
	if len(clips) != 1 || clips[0].DurationMS != 8420 || clips[0].AspectRatio != "9:16" {
		t.Fatalf("expected DurationMS=8420 (8300+120) and 9:16, got %+v", clips)
	}

	short := drama.BuildPushClips([]drama.Shot{
		{
			ID:          "s_short_vo",
			SequenceNo:  1,
			Title:       "短台词",
			TenElements: drama.TenElements{DurationSec: 5, Dialogue: "走吧", AspectRatio: "9:16"},
			Candidates: []drama.ShotCandidate{
				{ID: "cv", Kind: "video", Status: "succeeded", MediaURL: "/api/v1/media/outputs/w/v.mp4"},
				{ID: "ca", Kind: "audio", Status: "succeeded", MediaURL: "/api/v1/media/outputs/w/a.mp3", DurationMS: 3000},
			},
		},
	}, assets)
	if len(short) != 1 || short[0].DurationMS != 3120 {
		t.Fatalf("expected short voice to shrink slot to 3120, got %+v", short)
	}
}
