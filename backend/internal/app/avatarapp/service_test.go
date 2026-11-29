package avatarapp

import (
	"context"
	"errors"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/avatar"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type memAvatarStore struct {
	profiles map[string]avatar.AvatarProfile
	jobs     map[string]avatar.AvatarJob
	lives    map[string]avatar.LiveSession
}

func newMemAvatarStore() *memAvatarStore {
	return &memAvatarStore{
		profiles: map[string]avatar.AvatarProfile{},
		jobs:     map[string]avatar.AvatarJob{},
		lives:    map[string]avatar.LiveSession{},
	}
}

func (m *memAvatarStore) ListProfiles(_ context.Context, wsID string) ([]avatar.AvatarProfile, error) {
	var out []avatar.AvatarProfile
	for _, p := range m.profiles {
		if p.WorkspaceID == wsID {
			out = append(out, p)
		}
	}
	return out, nil
}
func (m *memAvatarStore) GetProfile(_ context.Context, id string) (*avatar.AvatarProfile, error) {
	p, ok := m.profiles[id]
	if !ok {
		return nil, avatar.ErrNotFound("数字人档案不存在")
	}
	return &p, nil
}
func (m *memAvatarStore) CreateProfile(_ context.Context, p avatar.AvatarProfile) (*avatar.AvatarProfile, error) {
	m.profiles[p.ID] = p
	return &p, nil
}
func (m *memAvatarStore) ListJobs(_ context.Context, wsID string) ([]avatar.AvatarJob, error) {
	var out []avatar.AvatarJob
	for _, j := range m.jobs {
		if j.WorkspaceID == wsID {
			out = append(out, j)
		}
	}
	return out, nil
}
func (m *memAvatarStore) CreateJob(_ context.Context, j avatar.AvatarJob) (*avatar.AvatarJob, error) {
	m.jobs[j.ID] = j
	return &j, nil
}
func (m *memAvatarStore) ListLiveSessions(_ context.Context, wsID string) ([]avatar.LiveSession, error) {
	var out []avatar.LiveSession
	for _, l := range m.lives {
		if l.WorkspaceID == wsID {
			out = append(out, l)
		}
	}
	return out, nil
}
func (m *memAvatarStore) GetLiveSession(_ context.Context, id string) (*avatar.LiveSession, error) {
	l, ok := m.lives[id]
	if !ok {
		return nil, avatar.ErrNotFound("直播场次不存在")
	}
	return &l, nil
}
func (m *memAvatarStore) CreateLiveSession(_ context.Context, s avatar.LiveSession) (*avatar.LiveSession, error) {
	m.lives[s.ID] = s
	return &s, nil
}
func (m *memAvatarStore) UpdateLiveSession(_ context.Context, s avatar.LiveSession) (*avatar.LiveSession, error) {
	m.lives[s.ID] = s
	return &s, nil
}

func TestAvatarAdminOnlyAndLiveTakeover(t *testing.T) {
	svc := NewService(newMemAvatarStore(), nil, nil)
	ctx := context.Background()

	designer := iam.SubjectContext{UserID: "u_des"}
	if _, err := svc.ListProfiles(ctx, designer, "ws_1"); err == nil {
		t.Fatal("expected designer to be blocked")
	} else {
		var iErr *iam.Error
		if !errors.As(err, &iErr) || iErr.Code != "avatar_admin_required" {
			t.Fatalf("expected avatar_admin_required, got %v", err)
		}
	}

	admin := iam.SubjectContext{
		UserID: "u_admin",
		Access: iam.EffectiveAccess{
			IsSuperAdmin:  true,
			PermissionSet: map[string]bool{"avatar:studio:full_control": true},
		},
	}
	prof, err := svc.CreateProfile(ctx, admin, CreateProfileInput{
		WorkspaceID:      "ws_1",
		Name:             "高管科普数字分身",
		PortraitImageURL: "s3://studio/avatars/exec.png",
		VoiceID:          "voice_corp_narrator",
		PreferredEngine:  avatar.EngineMuseTalk15,
	})
	if err != nil || !prof.AIWatermarkRequired {
		t.Fatalf("CreateProfile failed: %v %+v", err, prof)
	}

	job, err := svc.CreateScienceVideoJob(ctx, admin, CreateScienceJobInput{
		WorkspaceID:     "ws_1",
		AvatarProfileID: prof.ID,
		ScriptText:      "欢迎收看本期企业级大模型原理科普。",
	})
	if err != nil || !job.AIWatermarkApplied {
		t.Fatalf("CreateScienceVideoJob failed: %v", err)
	}

	rtc, err := svc.NegotiateWebRTC(ctx, admin, avatar.WebRTCSignalRequest{
		AvatarProfileID: prof.ID,
		SDPOffer:        "v=0\r\n",
		BargeInEnabled:  true,
	})
	if err != nil || rtc.VAD != "silero_vad" {
		t.Fatalf("NegotiateWebRTC failed: %v %+v", err, rtc)
	}

	live, err := svc.StartLiveSession(ctx, admin, StartLiveSessionInput{
		WorkspaceID:     "ws_1",
		AvatarProfileID: prof.ID,
		Title:           "企业开放日导播台",
		OutputMode:      avatar.OutputOBSClean,
	})
	if err != nil || live.State != avatar.LiveScriptCruise {
		t.Fatalf("StartLiveSession failed: %v", err)
	}
	live, err = svc.SwitchLiveState(ctx, admin, live.ID, avatar.LiveHumanTakeover)
	if err != nil || !live.HumanTakeoverActive {
		t.Fatalf("SwitchLiveState human_takeover failed: %v %+v", err, live)
	}
}
