package agentic

import (
	"path/filepath"
	"slices"
	"strings"
)

// AllowedStdioCommands enumerates strictly vetted container-local MCP helper binaries.
// Arbitrary shell interpreters (sh, bash, cmd, powershell, python, node) are permanently forbidden.
var AllowedStdioCommands = []string{
	"studio-mcp-comfy",
	"studio-mcp-figma",
	"studio-mcp-brand",
	"studio-mcp-asset",
	"studio-mcp-douyin",
	"studio-mcp-feishu",
	"studio-mcp-xiaohongshu",
}

func ValidateMCPServerInput(code, displayName string, transport MCPTransport, endpointURL, stdioCmd string, timeoutMS int) error {
	if _, err := ValidateSlug(code); err != nil {
		return NewFieldError(400, "invalid_input", "MCP 服务编码仅允许小写字母、数字、连字符和下划线", "server_code")
	}
	if strings.TrimSpace(displayName) == "" {
		return NewFieldError(400, "invalid_input", "MCP 服务名称不能为空", "display_name")
	}
	if timeoutMS < 500 || timeoutMS > 120000 {
		return NewFieldError(400, "invalid_input", "MCP 超时时间需在 500 至 120000 毫秒之间", "timeout_ms")
	}
	switch transport {
	case MCPStreamableHTTP, MCPSSE:
		v := strings.TrimSpace(endpointURL)
		var rest string
		switch {
		case strings.HasPrefix(v, "https://"):
			rest = strings.TrimPrefix(v, "https://")
		case strings.HasPrefix(v, "http://"):
			rest = strings.TrimPrefix(v, "http://")
		default:
			return NewFieldError(400, "invalid_input", "StreamableHTTP / SSE 模式必须配置有效的 http 或 https 端点", "endpoint_url")
		}
		host := rest
		if idx := strings.IndexAny(host, "/?#"); idx >= 0 {
			host = host[:idx]
		}
		if strings.TrimSpace(host) == "" || strings.ContainsAny(v, " \t\n\r") {
			return NewFieldError(400, "invalid_input", "StreamableHTTP / SSE 模式必须配置有效的 http 或 https 端点", "endpoint_url")
		}
	case MCPStdio:
		cmd := strings.TrimSpace(stdioCmd)
		if cmd == "" || strings.ContainsAny(cmd, " \t\n\r;|&$`><") || strings.Contains(cmd, "/") || strings.Contains(cmd, "\\") || filepath.Base(cmd) != cmd {
			return ErrMCPStdioDisallowed("禁止在 STDIO 命令中包含路径分隔符或 Shell 元字符，仅允许平台受控白名单二进制名")
		}
		if !slices.Contains(AllowedStdioCommands, cmd) {
			return ErrMCPStdioDisallowed("该 STDIO 二进制不在平台安全白名单内，已拦截以防宿主机命令注入")
		}
	default:
		return NewFieldError(400, "invalid_input", "不支持的 MCP 传输协议类型", "transport")
	}
	return nil
}

// IsToolAllowed checks server allowlist and role permissions before exposing or invoking an MCP tool.
func IsToolAllowed(server MCPServer, toolName string, roleCodes []string, isSuperAdmin bool) bool {
	if server.Status != "active" {
		return false
	}
	if len(server.ToolAllowlist) > 0 && !slices.Contains(server.ToolAllowlist, toolName) && !slices.Contains(server.ToolAllowlist, "*") {
		return false
	}
	if isSuperAdmin || len(server.AllowedRoles) == 0 {
		return true
	}
	for _, rc := range roleCodes {
		if slices.Contains(server.AllowedRoles, rc) {
			return true
		}
	}
	return false
}
