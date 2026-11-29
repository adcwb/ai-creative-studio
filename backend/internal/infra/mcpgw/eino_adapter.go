package mcpgw

import (
	"context"
	"encoding/json"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	einoTool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// EinoTool adapts an allowlisted MCP tool into CloudWeGo Eino's InvokableTool interface.
type EinoTool struct {
	Client       *Client
	Server       agentic.MCPServer
	AuthHeaders  map[string]string
	Descriptor   agentic.MCPToolDescriptor
	RoleCodes    []string
	IsSuperAdmin bool
}

var _ einoTool.InvokableTool = (*EinoTool)(nil)

func (t *EinoTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: t.Server.ServerCode + "__" + t.Descriptor.Name,
		Desc: t.Descriptor.Description,
	}, nil
}

func (t *EinoTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...einoTool.Option) (string, error) {
	args := map[string]any{}
	if argumentsInJSON != "" {
		_ = json.Unmarshal([]byte(argumentsInJSON), &args)
	}
	return t.Client.CallTool(ctx, t.Server, t.AuthHeaders, t.Descriptor.Name, args, t.RoleCodes, t.IsSuperAdmin)
}

// WrapServerTools constructs Eino InvokableTool adapters for every role-permitted tool on an MCP server.
func WrapServerTools(client *Client, server agentic.MCPServer, authHeaders map[string]string, roleCodes []string, isSuperAdmin bool) []einoTool.BaseTool {
	var tools []einoTool.BaseTool
	for _, desc := range server.DiscoveredTools {
		if !agentic.IsToolAllowed(server, desc.Name, roleCodes, isSuperAdmin) {
			continue
		}
		tools = append(tools, &EinoTool{
			Client:       client,
			Server:       server,
			AuthHeaders:  authHeaders,
			Descriptor:   desc,
			RoleCodes:    roleCodes,
			IsSuperAdmin: isSuperAdmin,
		})
	}
	return tools
}
