package avatar

import "testing"

func TestWatermarkEnforcementAndLiveStateMachine(t *testing.T) {
	prof := AvatarProfile{
		Name:                "企业主理人",
		PortraitImageURL:    "s3://studio/avatars/host.png",
		VoiceID:             "voice_corp_narrator",
		PreferredEngine:     EngineEchoMimicV2,
		AIWatermarkRequired: false, // caller tries disabling -> forced true
	}
	if err := ValidateProfile(&prof); err != nil {
		t.Fatalf("ValidateProfile failed: %v", err)
	}
	if !prof.AIWatermarkRequired {
		t.Fatal("expected mandatory AIWatermarkRequired = true")
	}

	sess := LiveSession{
		ID:         "live_1",
		State:      LiveScriptCruise,
		OutputMode: OutputOBSClean,
	}
	if err := EnqueueDanmaku(&sess, DanmakuItem{ID: "d1", Author: "Alice", Content: "这个产品怎么私有部署？", Priority: 1}); err != nil {
		t.Fatalf("EnqueueDanmaku d1 failed: %v", err)
	}
	if err := EnqueueDanmaku(&sess, DanmakuItem{ID: "d2", Author: "VIP", Content: "支持 K8s 吗？", Priority: 10}); err != nil {
		t.Fatalf("EnqueueDanmaku d2 failed: %v", err)
	}
	if sess.State != LiveDanmakuInterject || sess.DanmakuQueue[0].ID != "d2" {
		t.Fatalf("expected priority sort + interject state, got state=%s queue=%+v", sess.State, sess.DanmakuQueue)
	}

	if err := TransitionLiveState(&sess, LiveHumanTakeover); err != nil {
		t.Fatalf("TransitionLiveState human takeover failed: %v", err)
	}
	if !sess.HumanTakeoverActive || !sess.AIWatermarkApplied {
		t.Fatalf("expected human_takeover_active and ai_watermark_applied true: %+v", sess)
	}
	if err := TransitionLiveState(&sess, LiveStopped); err != nil {
		t.Fatalf("stop failed: %v", err)
	}
	if err := EnqueueDanmaku(&sess, DanmakuItem{ID: "d3", Content: "too late"}); err == nil {
		t.Fatal("expected error enqueuing into stopped session")
	}
}
