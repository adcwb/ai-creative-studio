package drama

import "testing"

func TestSplitScriptParagraphsAndContinuity(t *testing.T) {
	paras := SplitScriptParagraphs("林岚：大家准备好进入光影实验室。\n\n旁白: 镜头缓缓推进至银色工作台。")
	if len(paras) != 2 {
		t.Fatalf("expected 2 paragraphs, got %d", len(paras))
	}
	if paras[0].Speaker != "林岚" || paras[1].ID != "para_2" {
		t.Fatalf("unexpected parsed paragraphs: %+v", paras)
	}

	ep := Episode{ID: "ep_1", Paragraphs: paras}
	assets := []BibleAsset{
		{ID: "asset_char_1", SeriesID: "ser_1", Kind: AssetCharacter, Name: "林岚", LockedVer: 2, VoiceID: ""},
	}
	shots := []Shot{
		{
			ID:                "shot_1",
			EpisodeID:         "ep_1",
			SequenceNo:        1,
			SourceParagraphID: "para_missing",
			Title:             "开场近景",
			TenElements: TenElements{
				SubjectAction: "林岚推门而入",
				Dialogue:      "欢迎来到实验室。",
				DurationSec:   4.5,
				AspectRatio:   "16:9",
			},
			PinnedAssets: []AssetPinRef{
				{AssetID: "asset_char_1", AssetKind: AssetCharacter, PinnedVersion: 1},
			},
		},
	}

	conflicts := CheckContinuity(ep, assets, shots)
	if len(conflicts) != 3 {
		t.Fatalf("expected 3 continuity conflicts (orphan_paragraph, stale_asset_version, missing_character_voice), got %+v", conflicts)
	}

	// Targeted repair for one shot fixes all 3 issues and leaves 0 conflicts.
	repaired, fixedCount := RepairContinuity(ep, assets, shots, "shot_1", "")
	if fixedCount != 3 || len(repaired) != 1 {
		t.Fatalf("expected 3 fixes on 1 shot, got fixed=%d len=%d", fixedCount, len(repaired))
	}
	if got := CheckContinuity(ep, assets, repaired); len(got) != 0 {
		t.Fatalf("expected 0 conflicts after RepairContinuity, got %+v", got)
	}

	// Dangling missing_asset pin is also removed by RepairContinuity.
	dangling := []Shot{
		{
			ID:                "shot_2",
			EpisodeID:         "ep_1",
			SequenceNo:        2,
			SourceParagraphID: "para_2",
			Title:             "道具特写",
			TenElements:       TenElements{SubjectAction: "扫描仪特写", DurationSec: 4, AspectRatio: "16:9"},
			PinnedAssets:      []AssetPinRef{{AssetID: "asset_deleted", AssetKind: AssetProp, PinnedVersion: 1}},
		},
	}
	repairedDangling, danglingFixed := RepairContinuity(ep, assets, dangling, "", "asset_deleted")
	if danglingFixed != 1 || len(repairedDangling) != 1 || len(repairedDangling[0].PinnedAssets) != 0 {
		t.Fatalf("expected dangling asset pin removed, got fixed=%d shots=%+v", danglingFixed, repairedDangling)
	}

	assets[0].VoiceID = "voice_corp_narrator"
	shots[0].PinnedAssets[0].PinnedVersion = 2
	shots[0].SourceParagraphID = "para_1"
	if got := CheckContinuity(ep, assets, shots); len(got) != 0 {
		t.Fatalf("expected 0 conflicts after repair, got %+v", got)
	}

	shots[0].Candidates = []ShotCandidate{
		{ID: "cand_1", TaskID: "t_1", SlotCode: "drama.shot_image", Status: "succeeded", MediaURL: "/api/v1/media/outputs/ws_1/t_1.png", Selected: true},
	}
	shots[0].SelectedCandidateID = "cand_1"
	clips := BuildPushClips(shots, assets)
	if len(clips) != 1 || clips[0].DurationMS != 4500 || clips[0].VoiceID != "voice_corp_narrator" || clips[0].MediaURL != "/api/v1/media/outputs/ws_1/t_1.png" {
		t.Fatalf("unexpected push clips: %+v", clips)
	}
}

func TestBuildPushClipsPrefersGeneratedVideoOverSelectedOpeningFrame(t *testing.T) {
	shot := Shot{ID: "shot_one", SelectedCandidateID: "opening", Candidates: []ShotCandidate{
		{ID: "opening", Kind: "image", Status: "succeeded", MediaURL: "/media/opening.png"},
		{ID: "video", Kind: "video", Status: "succeeded", MediaURL: "/media/shot.mp4"},
		{ID: "queued", Kind: "video", Status: "queued", MediaURL: "/media/queued.mp4"},
	}}
	clips := BuildPushClips([]Shot{shot}, nil)
	if len(clips) != 1 || clips[0].MediaURL != "/media/shot.mp4" || !clips[0].HasVideo {
		t.Fatalf("the opening frame displaced a completed video: %+v", clips)
	}
}
