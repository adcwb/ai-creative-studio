package douyinapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/douyin"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type fakeRunner struct {
	installed     bool
	writeReady    bool
	lastUserSeg   string
	lastForce     bool
	lastItemID    string
	lastCount     int
	authStatus    douyin.StatusReport
	beginResult   douyin.AuthBeginResult
	completeRes   douyin.AuthCompleteResult
	videos        douyin.VideoListResult
	favorites     douyin.VideoListResult
	extractedText douyin.VideoTextResult
}

func (f *fakeRunner) BinaryStatus(_ context.Context) (bool, string, string, bool, string, bool) {
	if !f.installed {
		return false, "", "", false, "", false
	}
	return true, "/app/data/bin/douyin-open-cli", "1.0.12", true, "/app/data/douyin-config/SKILL.md", f.writeReady
}

func (f *fakeRunner) AuthStatus(_ context.Context, userSegment string) (douyin.StatusReport, error) {
	f.lastUserSeg = userSegment
	return f.authStatus, nil
}

func (f *fakeRunner) BeginAuth(_ context.Context, userSegment string, force bool) (douyin.AuthBeginResult, error) {
	f.lastUserSeg = userSegment
	f.lastForce = force
	return f.beginResult, nil
}

func (f *fakeRunner) CompleteAuth(_ context.Context, userSegment string) (douyin.AuthCompleteResult, error) {
	f.lastUserSeg = userSegment
	return f.completeRes, nil
}

func (f *fakeRunner) Logout(_ context.Context, userSegment string) error {
	f.lastUserSeg = userSegment
	return nil
}

func (f *fakeRunner) ListVideos(_ context.Context, userSegment string, count int, _ int64) (douyin.VideoListResult, error) {
	f.lastUserSeg = userSegment
	f.lastCount = count
	return f.videos, nil
}

func (f *fakeRunner) ListFavorites(_ context.Context, userSegment string, count int, _ int64) (douyin.VideoListResult, error) {
	f.lastUserSeg = userSegment
	f.lastCount = count
	return f.favorites, nil
}

func (f *fakeRunner) ExtractVideoText(_ context.Context, userSegment string, itemID string) (douyin.VideoTextResult, error) {
	f.lastUserSeg = userSegment
	f.lastItemID = itemID
	return f.extractedText, nil
}

type fakeInstaller struct {
	latest string
}

func (f *fakeInstaller) CheckLatestVersion(_ context.Context) (string, error) {
	return f.latest, nil
}

func (f *fakeInstaller) InstallOrUpdate(_ context.Context) (string, string, string, error) {
	return "1.0.12", "/app/data/bin/douyin-open-cli", "/app/data/douyin-config/SKILL.md", nil
}

type fakeAudit struct {
	entries []iam.AuditLogEntry
}

func (a *fakeAudit) WriteAuditLog(_ context.Context, entry iam.AuditLogEntry) error {
	a.entries = append(a.entries, entry)
	return nil
}

type fakeIDs struct{}

func (fakeIDs) NewToken() (string, error) { return "tok_0123456789abcdef", nil }

func TestAdminInstallRequiresAdminPermissionAndAudits(t *testing.T) {
	runner := &fakeRunner{}
	installer := &fakeInstaller{latest: "1.0.12"}
	audit := &fakeAudit{}
	svc := NewService(runner, installer, fakeIDs{})
	svc.SetAuditWriter(audit)

	regular := iam.SubjectContext{UserID: "usr_1"}
	if _, err := svc.InstallCLI(context.Background(), regular); err == nil {
		t.Fatal("expected permission denied for regular user")
	}

	admin := iam.SubjectContext{
		UserID: "usr_admin",
		Access: iam.EffectiveAccess{IsSuperAdmin: true},
	}
	res, err := svc.InstallCLI(context.Background(), admin)
	if err != nil {
		t.Fatalf("InstallCLI failed: %v", err)
	}
	if !res.Installed || res.Version != "1.0.12" {
		t.Fatalf("unexpected install report: %+v", res)
	}
	if len(audit.entries) != 1 || audit.entries[0].Action != "agent.douyin_cli.install" {
		t.Fatalf("expected audit log entry, got %+v", audit.entries)
	}
}

func TestPerUserAuthIsolationAndTranscriptFlow(t *testing.T) {
	exp := time.Now().Add(12 * time.Hour)
	runner := &fakeRunner{
		installed: true,
		authStatus: douyin.StatusReport{
			LoggedIn:         true,
			CredentialStatus: "valid",
			OpenID:           "open_abc",
			ExpiresAt:        &exp,
		},
		beginResult: douyin.AuthBeginResult{
			Status:    "pending",
			QRDataURI: "data:image/png;base64,AAAA",
		},
		extractedText: douyin.VideoTextResult{
			ItemID:          "744123456789",
			HighQualityText: "开场黄金三秒镜头拆解文案",
		},
	}
	svc := NewService(runner, &fakeInstaller{latest: "1.0.13"}, fakeIDs{})
	actor := iam.SubjectContext{UserID: "usr/alice@corp"}

	st, err := svc.GetUserStatus(context.Background(), actor)
	if err != nil || !st.LoggedIn || st.OpenID != "open_abc" {
		t.Fatalf("unexpected user status: %+v err=%v", st, err)
	}
	if runner.lastUserSeg != "usr_alice_corp" {
		t.Fatalf("expected sanitized user segment, got %q", runner.lastUserSeg)
	}

	begin, err := svc.BeginAuth(context.Background(), actor, true)
	if err != nil || !runner.lastForce || begin.QRDataURI == "" {
		t.Fatalf("BeginAuth failed: %+v err=%v", begin, err)
	}

	txt, err := svc.ExtractVideoText(context.Background(), actor, "744123456789")
	if err != nil || !strings.Contains(txt.HighQualityText, "黄金三秒") {
		t.Fatalf("ExtractVideoText failed: %+v err=%v", txt, err)
	}

	if _, err := svc.ExtractVideoText(context.Background(), actor, "../bad"); err == nil {
		t.Fatal("expected validation error for malformed item_id")
	} else {
		var dErr *douyin.Error
		if !errors.As(err, &dErr) || dErr.HTTPStatus != 400 {
			t.Fatalf("expected 400 douyin.Error, got %v", err)
		}
	}
}

func TestPreparePublishFormatsCaptionAndBridgeFlow(t *testing.T) {
	runner := &fakeRunner{installed: true, writeReady: false}
	svc := NewService(runner, nil, fakeIDs{})
	actor := iam.SubjectContext{UserID: "usr_1"}

	plan, err := svc.PreparePublish(context.Background(), actor, douyin.PublishPrepInput{
		ProjectID: "ed_123",
		Title:     "企业短剧第一集",
		Hashtags:  []string{"#AI短剧", "赛博科幻", "AI短剧"},
		Width:     1920,
		Height:    1080,
	})
	if err != nil {
		t.Fatalf("PreparePublish failed: %v", err)
	}
	if plan.CLICapabilityMode != "cli_read_plus_jianying_bridge" {
		t.Fatalf("unexpected mode: %s", plan.CLICapabilityMode)
	}
	if !strings.Contains(plan.FormattedCaption, "#AI短剧 #赛博科幻") {
		t.Fatalf("unexpected caption: %q", plan.FormattedCaption)
	}
	if !plan.JianyingReady || len(plan.Warnings) == 0 {
		t.Fatalf("expected JianyingReady and 16:9 warning, got %+v", plan)
	}
}
