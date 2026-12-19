package agentclient

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool/builtin"
)

// AddMCPServer sends launch facts; the server owns scope, revision and initial enabled state.
func (c *Client) AddMCPServer(
	ctx context.Context,
	sessionID int64,
	callID string,
	global bool,
	server sessionwire.MCPServer,
) (string, error) {
	response, err := c.mcpRegistry.ChangeMcpServer(ctx, &agentv1.ChangeMcpServerRequest{
		SessionId:  sessionID,
		ToolCallId: callID,
		Global:     global,
		Name:       server.Name,
		Change: &agentv1.ChangeMcpServerRequest_Add{Add: &agentv1.McpServerLaunch{
			Command: server.Command,
			Args:    server.Args,
			Env:     server.Env,
		}},
	})

	return response.GetReceipt(), restoreError(err)
}

// RemoveMCPServer removes a definition from the global scope or the checked session's project.
func (c *Client) RemoveMCPServer(
	ctx context.Context,
	sessionID int64,
	callID string,
	global bool,
	name string,
) (string, error) {
	response, err := c.mcpRegistry.ChangeMcpServer(ctx, &agentv1.ChangeMcpServerRequest{
		SessionId:  sessionID,
		ToolCallId: callID,
		Global:     global,
		Name:       name,
		Change:     &agentv1.ChangeMcpServerRequest_Remove{Remove: &emptypb.Empty{}},
	})

	return response.GetReceipt(), restoreError(err)
}

// SetMCPServerEnabled preserves an explicit false as a change rather than an omitted field.
func (c *Client) SetMCPServerEnabled(
	ctx context.Context,
	sessionID int64,
	callID string,
	global bool,
	name string,
	enabled bool,
) (string, error) {
	response, err := c.mcpRegistry.ChangeMcpServer(ctx, &agentv1.ChangeMcpServerRequest{
		SessionId:  sessionID,
		ToolCallId: callID,
		Global:     global,
		Name:       name,
		Change:     &agentv1.ChangeMcpServerRequest_Enabled{Enabled: enabled},
	})

	return response.GetReceipt(), restoreError(err)
}

// ListMCPServers receives environment-variable names without any values.
func (c *Client) ListMCPServers(
	ctx context.Context,
	sessionID int64,
) ([]builtin.MCPServerEntry, []builtin.MCPServerEntry, error) {
	response, err := c.mcpRegistry.ListMcpServers(ctx, &agentv1.ListMcpServersRequest{SessionId: sessionID})
	if err != nil {
		return nil, nil, restoreError(err)
	}

	return mcpServerEntries(response.GetGlobals()), mcpServerEntries(response.GetProject()), nil
}

func mcpServerEntries(messages []*agentv1.McpServer) []builtin.MCPServerEntry {
	if len(messages) == 0 {
		return nil
	}

	servers := make([]builtin.MCPServerEntry, 0, len(messages))

	for _, message := range messages {
		servers = append(servers, builtin.MCPServerEntry{
			Name:     message.GetName(),
			Command:  message.GetCommand(),
			Args:     message.GetArgs(),
			EnvNames: message.GetEnvNames(),
			Enabled:  message.GetEnabled(),
		})
	}

	return servers
}
