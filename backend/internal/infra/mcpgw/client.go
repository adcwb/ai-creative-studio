// Package mcpgw implements a clean-room JSON-RPC 2.0 MCP client gateway supporting
// StreamableHTTP, SSE, and strictly allowlisted STDIO subprocesses, plus Eino tool adapters.
package mcpgw

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

// Client connects to configured MCP servers and enforces hard STDIO and header policies.
type Client struct {
	HTTPClient *http.Client
	nextID     atomic.Int64
}

func NewClient(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{HTTPClient: httpClient}
}

type rpcRequest struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      int64          `json:"id"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error,omitempty"`
}

// ProbeAndDiscover runs MCP initialize + tools/list and returns discovered tool descriptors.
func (c *Client) ProbeAndDiscover(ctx context.Context, server agentic.MCPServer, authHeaders map[string]string) ([]agentic.MCPToolDescriptor, error) {
	if err := agentic.ValidateMCPServerInput(server.ServerCode, server.DisplayName, server.Transport, server.EndpointURL, server.StdioCommand, server.TimeoutMS); err != nil {
		return nil, err
	}
	// Best-effort initialize handshake followed by tools/list
	_, _ = c.callRPC(ctx, server, authHeaders, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"clientInfo":      map[string]any{"name": "ai-creative-studio", "version": "2.0.0"},
	})
	raw, err := c.callRPC(ctx, server, authHeaders, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Tools []agentic.MCPToolDescriptor `json:"tools"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse mcp tools/list response: %w", err)
	}
	if parsed.Tools == nil {
		parsed.Tools = []agentic.MCPToolDescriptor{}
	}
	return parsed.Tools, nil
}

// CallTool invokes tools/call on the target MCP server if allowlisted.
func (c *Client) CallTool(ctx context.Context, server agentic.MCPServer, authHeaders map[string]string, toolName string, args map[string]any, roleCodes []string, isSuperAdmin bool) (string, error) {
	if !agentic.IsToolAllowed(server, toolName, roleCodes, isSuperAdmin) {
		return "", agentic.ErrMCPToolDenied("当前角色或服务白名单禁止调用工具 " + toolName)
	}
	raw, err := c.callRPC(ctx, server, authHeaders, "tools/call", map[string]any{
		"name":      toolName,
		"arguments": args,
	})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (c *Client) callRPC(ctx context.Context, server agentic.MCPServer, authHeaders map[string]string, method string, params map[string]any) (json.RawMessage, error) {
	timeout := time.Duration(server.TimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	reqBody := rpcRequest{
		JSONRPC: "2.0",
		ID:      c.nextID.Add(1),
		Method:  method,
		Params:  params,
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	switch server.Transport {
	case agentic.MCPStreamableHTTP, agentic.MCPSSE:
		return c.callHTTP(reqCtx, server.EndpointURL, authHeaders, payload)
	case agentic.MCPStdio:
		return c.callStdio(reqCtx, server.StdioCommand, server.StdioArgs, payload)
	default:
		return nil, agentic.NewFieldError(400, "invalid_input", "不支持的 MCP 传输模式", "transport")
	}
}

func (c *Client) callHTTP(ctx context.Context, endpoint string, authHeaders map[string]string, payload []byte) (json.RawMessage, error) {
	if err := netguard.ValidateOutboundEndpoint(endpoint); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(endpoint), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range authHeaders {
		if strings.TrimSpace(k) != "" {
			req.Header.Set(k, v)
		}
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("mcp endpoint HTTP %d", resp.StatusCode)
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/event-stream") {
		return readSSERPCResult(resp.Body)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return decodeRPCResponse(body)
}

func readSSERPCResult(r io.Reader) (json.RawMessage, error) {
	scanner := bufio.NewScanner(io.LimitReader(r, 4<<20))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "data:") {
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if data == "" || data == "[DONE]" {
				continue
			}
			return decodeRPCResponse([]byte(data))
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("empty sse rpc response")
}

func (c *Client) callStdio(ctx context.Context, command string, args []string, payload []byte) (json.RawMessage, error) {
	cmdName := strings.TrimSpace(command)
	if filepath.Base(cmdName) != cmdName || !slices.Contains(agentic.AllowedStdioCommands, cmdName) {
		return nil, agentic.ErrMCPStdioDisallowed("禁止执行非白名单 STDIO 二进制: " + cmdName)
	}
	// #nosec G204 -- cmdName is strictly checked against compiled-in agentic.AllowedStdioCommands
	cmd := exec.CommandContext(ctx, cmdName, args...)
	cmd.Stdin = bytes.NewReader(append(payload, '\n'))
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("stdio mcp command failed: %w", err)
	}
	firstLine, _, _ := bytes.Cut(bytes.TrimSpace(out), []byte("\n"))
	return decodeRPCResponse(firstLine)
}

func decodeRPCResponse(raw []byte) (json.RawMessage, error) {
	var resp rpcResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("mcp rpc error (%d): %s", resp.Error.Code, resp.Error.Message)
	}
	return resp.Result, nil
}
