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

	assets[0].VoiceID = "voice_corp_narrator"
	shots[0].PinnedAssets[0].PinnedVersion = 2
	shots[0].SourceParagraphID = "para_1"
	if got := CheckContinuity(ep, assets, shots); len(got) != 0 {
		t.Fatalf("expected 0 conflicts after repair, got %+v", got)
	}

	clips := BuildPushClips(shots, assets)
	if len(clips) != 1 || clips[0].DurationMS != 4500 || clips[0].VoiceID != "voice_corp_narrator" {
		t.Fatalf("unexpected push clips: %+v", clips)
	}
}
