package connectors

import (
	"context"
	"fmt"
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
