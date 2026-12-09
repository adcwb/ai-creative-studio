package connectors

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
)

func buildFakeConnectorCLI(t *testing.T, name, goSrc string) string {
	t.Helper()
	srcDir := t.TempDir()
	mainPath := filepath.Join(srcDir, "main.go")
	if err := os.WriteFile(mainPath, []byte(goSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	binName := name
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(t.TempDir(), binName)
	cmd := exec.Command("go", "build", "-o", binPath, mainPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake %s failed: %v\n%s", name, err, string(out))
	}
	return binPath
}

func TestStateStoreAndRegistryOrder(t *testing.T) {
	dataDir := t.TempDir()
	store := NewFileStateStore(dataDir)
	if err := store.Upsert(connector.ConfigState{Code: "feishu", Enabled: false, BinaryOverride: "/tmp/lark"}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	reloaded := NewFileStateStore(dataDir)
	got, ok := reloaded.Get("feishu")
	if !ok || got.Enabled || got.BinaryOverride != "/tmp/lark" {
		t.Fatalf("expected persisted state, got ok=%v state=%+v", ok, got)
	}

	reg := NewDefaultRegistry(dataDir, nil, nil)
	list := reg.List()
	if len(list) != 3 || list[0].Meta().Code != "douyin" || list[1].Meta().Code != "feishu" || list[2].Meta().Code != "xiaohongshu" {
		t.Fatalf("unexpected default registry order: %d", len(list))
	}
}

func TestFeishuAndXHSDriversIsolatedExecution(t *testing.T) {
	dataDir := t.TempDir()
	feishuBin := buildFakeConnectorCLI(t, "lark-cli", `package main
import (
	"fmt"
	"os"
)
func main() {
	a := os.Args[1:]
	if len(a) > 0 && a[0] == "--version" { fmt.Println("v2.1.0"); return }
	if len(a) >= 2 && a[0] == "auth" && a[1] == "status" {
		fmt.Printf("{\"logged_in\":true,\"open_id\":%q}\n", os.Getenv("HOME"))
		return
	}
	if len(a) >= 2 && a[0] == "doc" && a[1] == "search" {
		fmt.Println("{\"items\":[{\"token\":\"doc_1\",\"title\":\"科幻分镜大纲\",\"type\":\"docx\"}]}")
		return
	}
	if len(a) >= 2 && a[0] == "doc" && a[1] == "get" {
		fmt.Println("{\"data\":{\"title\":\"科幻分镜大纲\",\"content\":\"第一幕：空间站断电。\"}}")
		return
	}
}`)

	xhsBin := buildFakeConnectorCLI(t, "xhs", `package main
import (
	"fmt"
	"os"
)
func main() {
	a := os.Args[1:]
	if len(a) > 0 && a[0] == "--version" { fmt.Println("0.4.2"); return }
	if len(a) > 0 && a[0] == "status" { fmt.Println("{\"logged_in\":true,\"nickname\":\"creator\"}"); return }
	if len(a) > 0 && a[0] == "search" {
		fmt.Println("{\"items\":[{\"note_id\":\"note_9\",\"title\":\"暗房光影布光指南\",\"author\":\"LensLab\"}]}")
		return
	}
	if len(a) > 0 && a[0] == "read" {
		fmt.Println("{\"data\":{\"title\":\"暗房光影布光指南\",\"desc\":\"双柔光板冷紫镶边拍摄参数。\",\"images\":[\"https://img.example/1.jpg\"]}}")
		return
	}
}`)

	feishuDrv := NewFeishuDriver(dataDir)
	feishuDrv.versionURL = ""
	feishuCfg := connector.ConfigState{Code: "feishu", Enabled: true, BinaryOverride: feishuBin}
	fSt, err := feishuDrv.Status(context.Background(), "usr_alice", feishuCfg)
	if err != nil || !fSt.Installed || fSt.Version != "2.1.0" || !fSt.LoggedIn || !strings.Contains(fSt.AccountLabel, "usr_alice") {
		t.Fatalf("unexpected Feishu Status: %+v err=%v", fSt, err)
	}
	fDocs, err := feishuDrv.ListResources(context.Background(), "usr_alice", feishuCfg, connector.ResourceQuery{Kind: "docs", Query: "科幻"})
	if err != nil || len(fDocs.Items) != 1 || fDocs.Items[0].ID != "doc_1" {
		t.Fatalf("unexpected Feishu ListResources: %+v err=%v", fDocs, err)
	}
	fBody, err := feishuDrv.ReadResource(context.Background(), "usr_alice", feishuCfg, "doc_1", "docx")
	if err != nil || !strings.Contains(fBody.Text, "空间站断电") {
		t.Fatalf("unexpected Feishu ReadResource: %+v err=%v", fBody, err)
	}

	xhsDrv := NewXHSDriver(dataDir)
	xhsDrv.versionURL = ""
	xhsCfg := connector.ConfigState{Code: "xiaohongshu", Enabled: true, BinaryOverride: xhsBin}
	xAuth, err := xhsDrv.BeginAuth(context.Background(), "usr_bob", xhsCfg, connector.AuthBeginInput{Cookie: "web_session=abc"})
	if err != nil || xAuth.Status != "success" {
		t.Fatalf("expected Cookie auth to succeed, got %+v err=%v", xAuth, err)
	}
	xNotes, err := xhsDrv.ListResources(context.Background(), "usr_bob", xhsCfg, connector.ResourceQuery{Query: "暗房"})
	if err != nil || len(xNotes.Items) != 1 || xNotes.Items[0].ID != "note_9" {
		t.Fatalf("unexpected XHS ListResources: %+v err=%v", xNotes, err)
	}
	xBody, err := xhsDrv.ReadResource(context.Background(), "usr_bob", xhsCfg, "note_9", "xhs_note")
	if err != nil || len(xBody.ImageURLs) != 1 || !strings.Contains(xBody.Text, "双柔光板") {
		t.Fatalf("unexpected XHS ReadResource: %+v err=%v", xBody, err)
	}
	_ = fmt.Sprint(xBody)
}

func TestExtractAllowedAuthURLAndXHSCamoufoxFilter(t *testing.T) {
	camoufoxLog := "Fetching browser from https://github.com/daijro/camoufox/releases/download/v158.0.1-beta.41/camoufox-1.tar.xz..."
	if got := extractAllowedAuthURL(camoufoxLog, "xiaohongshu.com", "xhslink.com"); got != "" {
		t.Fatalf("expected github camoufox URL to be rejected, got %q", got)
	}
	if got := extractAllowedAuthURL("visit https://www.xiaohongshu.com/login?qr=123.", "xiaohongshu.com", "xhslink.com"); got != "https://www.xiaohongshu.com/login?qr=123" {
		t.Fatalf("expected trimmed xiaohongshu URL, got %q", got)
	}

	dataDir := t.TempDir()
	fakeXHS := buildFakeConnectorCLI(t, "xhs", `package main
import (
	"fmt"
	"os"
)
func main() {
	a := os.Args[1:]
	if len(a) > 0 && a[0] == "--version" { fmt.Println("0.6.4"); return }
	if len(a) >= 2 && a[0] == "login" && a[1] == "--qrcode" {
		fmt.Println("Downloading Camoufox from https://github.com/daijro/camoufox/releases/download/v158.0.1-beta.41/camoufox-1")
		return
	}
}`)
	xhsDrv := NewXHSDriver(dataDir)
	xhsDrv.versionURL = ""
	xhsCfg := connector.ConfigState{Code: "xiaohongshu", Enabled: true, BinaryOverride: fakeXHS}

	qrRes, err := xhsDrv.BeginAuth(context.Background(), "usr_qr", xhsCfg, connector.AuthBeginInput{})
	if err != nil {
		t.Fatalf("XHS BeginAuth unexpected error: %v", err)
	}
	if qrRes.AuthURL != "" || qrRes.Status != "manual_required" {
		t.Fatalf("expected AuthURL empty and manual_required when Camoufox link printed, got %+v", qrRes)
	}

	cookieRes, err := xhsDrv.BeginAuth(context.Background(), "usr_cookie", xhsCfg, connector.AuthBeginInput{Cookie: "a1=abc123; web_session=xyz789"})
	if err != nil || cookieRes.Status != "success" {
		t.Fatalf("expected Cookie auth success, got %+v err=%v", cookieRes, err)
	}
	cookiesJSON := filepath.Join(dataDir, "connectors", "xiaohongshu", "users", "usr_cookie", ".xhs-cli", "cookies.json")
	raw, err := os.ReadFile(cookiesJSON)
	if err != nil {
		t.Fatalf("expected cookies.json persisted, err=%v", err)
	}
	var parsed map[string]string
	if json.Unmarshal(raw, &parsed) != nil || parsed["a1"] != "abc123" || parsed["web_session"] != "xyz789" {
		t.Fatalf("unexpected cookies.json payload: %s", string(raw))
	}
}

func TestFeishuPersonalUserQROAuthFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/open-apis/authen/v2/oauth/token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":          0,
				"access_token":  "u-access-token-1",
				"refresh_token": "u-refresh-token-1",
				"expires_in":    7200,
			})
		case "/open-apis/authen/v1/user_info":
			if r.Header.Get("Authorization") != "Bearer u-access-token-1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"name":    "林岚",
					"open_id": "ou_personal_1",
				},
			})
		case "/open-apis/suite/docs-api/search/object":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"docs_entities": []map[string]any{
						{"docs_token": "docx_101", "docs_type": "docx", "title": "灯塔岛分镜脚本", "url": "https://feishu.cn/docx/docx_101"},
					},
				},
			})
		case "/open-apis/docx/v1/documents/docx_101/raw_content":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"content": "第一幕：潮退后的第七分钟，海面泛起微光。",
				},
			})
		case "/open-apis/docx/v1/documents/docx_101":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"document": map[string]any{"title": "灯塔岛分镜脚本"},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	drv := NewFeishuDriver(dataDir)
	drv.versionURL = ""
	drv.apiBase = srv.URL
	drv.accountsBase = "https://accounts.feishu.cn"
	drv.allowLoopbackForTest = true

	cfg := connector.ConfigState{
		Code:           "feishu",
		Enabled:        true,
		OAuthAppID:     "cli_platform_app",
		OAuthAppSecret: "sec_platform_secret",
	}

	beginRes, err := drv.BeginAuth(context.Background(), "usr_personal", cfg, connector.AuthBeginInput{
		RedirectOrigin: "https://studio.example.com",
	})
	if err != nil {
		t.Fatalf("Feishu BeginAuth failed: %v", err)
	}
	if beginRes.Status != "pending" || !strings.HasPrefix(beginRes.AuthURL, "https://accounts.feishu.cn/open-apis/authen/v1/authorize") {
		t.Fatalf("unexpected OAuth begin result: %+v", beginRes)
	}
	parsedAuthURL, err := url.Parse(beginRes.AuthURL)
	if err != nil {
		t.Fatalf("parse AuthURL failed: %v", err)
	}
	state := parsedAuthURL.Query().Get("state")
	if state == "" || parsedAuthURL.Query().Get("redirect_uri") != "https://studio.example.com/api/v1/connectors/feishu/oauth/callback" {
		t.Fatalf("unexpected OAuth query params: %v", parsedAuthURL.Query())
	}

	cbRes, err := drv.HandleOAuthCallback(context.Background(), cfg, "auth_code_999", state)
	if err != nil {
		t.Fatalf("HandleOAuthCallback failed: %v", err)
	}
	if cbRes.AccountLabel != "林岚" {
		t.Fatalf("expected account label 林岚, got %+v", cbRes)
	}

	comp, err := drv.CompleteAuth(context.Background(), "usr_personal", cfg)
	if err != nil || !comp.LoggedIn || comp.AccountLabel != "林岚" {
		t.Fatalf("expected CompleteAuth LoggedIn=true for usr_personal, got %+v err=%v", comp, err)
	}

	// Verify another user remains unauthenticated (strict per-user isolation)
	otherSt, err := drv.Status(context.Background(), "usr_other", cfg)
	if err != nil || otherSt.LoggedIn || !otherSt.OAuthConfigured || !otherSt.Installed {
		t.Fatalf("expected usr_other isolated & not logged in while OAuthConfigured=true, got %+v err=%v", otherSt, err)
	}

	docs, err := drv.ListResources(context.Background(), "usr_personal", cfg, connector.ResourceQuery{Kind: "docs", Query: "灯塔岛"})
	if err != nil || len(docs.Items) != 1 || docs.Items[0].ID != "docx_101" {
		t.Fatalf("unexpected OpenAPI ListResources: %+v err=%v", docs, err)
	}

	content, err := drv.ReadResource(context.Background(), "usr_personal", cfg, "docx_101", "docx")
	if err != nil || content.Title != "灯塔岛分镜脚本" || !strings.Contains(content.Text, "潮退后的第七分钟") {
		t.Fatalf("unexpected OpenAPI ReadResource: %+v err=%v", content, err)
	}

	if err := drv.Logout(context.Background(), "usr_personal", cfg); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	afterLogout, _ := drv.Status(context.Background(), "usr_personal", cfg)
	if afterLogout.LoggedIn {
		t.Fatalf("expected user logged out after Logout")
	}
}
