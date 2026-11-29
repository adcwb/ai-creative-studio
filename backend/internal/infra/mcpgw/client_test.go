package mcpgw

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
)

func TestMCPClient_StreamableHTTPAndEinoTool(t *testing.T) {
	var authSeen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authSeen = r.Header.Get("Authorization")
		var req rpcRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05"}}`))
		case "tools/list":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"list_brand_colors","description":"获取品牌色卡"},{"name":"delete_all","description":"危险删除"}]}}`))
		case "tools/call":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":3,"result":{"colors":["#FFFFFF","#111214"]}}`))
		}
	}))
	defer srv.Close()

	client := NewClient(srv.Client())
	server := agentic.MCPServer{
		ServerCode:    "brand-mcp",
		DisplayName:   "Brand MCP",
		Transport:     agentic.MCPStreamableHTTP,
		EndpointURL:   srv.URL,
		TimeoutMS:     5000,
		Status:        "active",
		ToolAllowlist: []string{"list_brand_colors"},
	}

	tools, err := client.ProbeAndDiscover(context.Background(), server, map[string]string{"Authorization": "Bearer mcp-tok"})
	if err != nil {
		t.Fatalf("ProbeAndDiscover failed: %v", err)
	}
	if len(tools) != 2 || authSeen != "Bearer mcp-tok" {
		t.Fatalf("unexpected probe result tools=%#v auth=%s", tools, authSeen)
	}
	server.DiscoveredTools = tools

	wrapped := WrapServerTools(client, server, map[string]string{"Authorization": "Bearer mcp-tok"}, []string{"designer"}, false)
	if len(wrapped) != 1 {
		t.Fatalf("expected only allowlisted tool wrapped, got %d", len(wrapped))
	}
	et := wrapped[0].(*EinoTool)
	res, err := et.InvokableRun(context.Background(), `{}`)
	if err != nil || !strings.Contains(res, "#FFFFFF") {
		t.Fatalf("Eino tool call failed: %s / %v", res, err)
	}

	// Non-allowlisted tool denied
	if _, err := client.CallTool(context.Background(), server, nil, "delete_all", nil, []string{"designer"}, false); err == nil {
		t.Fatal("expected non-allowlisted MCP tool call to fail")
	}
}
