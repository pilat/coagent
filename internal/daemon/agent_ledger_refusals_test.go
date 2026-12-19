package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestAgentLedgerCallsRefuseInvalidRows(t *testing.T) {
	t.Run("fresh schedule without a prompt", func(t *testing.T) {
		h := newHarness(t, harnessOptions{})
		root := h.createRoot(nil)
		agent := h.mgr.agents.of(root)
		_, err := agent.AddRecurring(h.ctx, root, "* * * * *", "", true)
		require.EqualError(t, err, "add recurring schedule: a fresh schedule requires a prompt")
		rows, err := h.schedules.ListSchedules(h.ctx, root)
		require.NoError(t, err)
		assert.Empty(t, rows)
	})
	t.Run("sleep without a result", func(t *testing.T) {
		h := newHarness(t, harnessOptions{})
		root := h.createRoot(nil)
		agent := h.mgr.agents.of(root)
		_, err := agent.AddSleep(h.ctx, root, "sleep-call", time.Now().Add(time.Hour), "")
		require.EqualError(t, err, "add sleep: result is required")
		rows, err := h.schedules.ListSchedules(h.ctx, root)
		require.NoError(t, err)
		assert.Empty(t, rows)
	})
	for _, tc := range []struct {
		name       string
		serverName string
		command    string
	}{
		{
			name:    "MCP server without a name",
			command: "run",
		},
		{
			name:       "MCP server without a command",
			serverName: "server",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, harnessOptions{})
			root := h.createRoot(nil)
			agent := h.mgr.agents.of(root)
			grantAgentTurn(t, h, root, tool.ConfigCommand)
			_, err := agent.AddMCPServer(h.ctx, root, "invalid-server", false, sessionwire.MCPServer{
				Name:    tc.serverName,
				Command: tc.command,
			})
			require.EqualError(t, err, "mcp server name and command are required")

			// The adapter preserves text but drops Connect codes; check the status on the wire too.
			server := h.mgr.agents.server
			token := server.Open(root)
			client := connect.NewClient(server.Transport(), func(next connect.ClientFunc) connect.ClientFunc {
				return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
					info, _ := connect.CallInfoForClientContext(ctx)
					info.RequestHeader().Set("Authorization", "Bearer "+token)

					return next(ctx, spec)
				}
			})
			registry := agentv1connect.NewMcpRegistryServiceClient(client)
			_, err = registry.ChangeMcpServer(h.ctx, &agentv1.ChangeMcpServerRequest{
				SessionId:  root,
				ToolCallId: "invalid-server-wire",
				Name:       tc.serverName,
				Change: &agentv1.ChangeMcpServerRequest_Add{Add: &agentv1.McpServerLaunch{
					Command: tc.command,
				}},
			})
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

			var remote *connect.Error

			if assert.ErrorAs(t, err, &remote) {
				assert.Equal(t, "mcp server name and command are required", remote.Message())
			}

			globals, project, err := h.mgr.mcpStore.ListAll(h.ctx, h.projectID)
			require.NoError(t, err)
			assert.Empty(t, globals)
			assert.Empty(t, project)
		})
	}
	t.Run("memory text length", func(t *testing.T) {
		h := newHarness(t, harnessOptions{memories: true})
		root := h.createRoot(nil)
		agent := h.mgr.agents.of(root)
		text := strings.Repeat("m", 200)
		id, err := agent.SaveMemory(h.ctx, root, text)
		require.NoError(t, err)
		assert.Positive(t, id)
		before, err := agent.ListMemories(h.ctx, root)
		require.NoError(t, err)
		require.Len(t, before, 1)
		assert.Equal(t, text, before[0].Text)
		_, err = agent.SaveMemory(h.ctx, root, text+"m")
		require.EqualError(t, err, "Text too long (201 chars, max 200). Please shorten it.")
		after, err := agent.ListMemories(h.ctx, root)
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})
	t.Run("memory count", func(t *testing.T) {
		h := newHarness(t, harnessOptions{memories: true})
		root := h.createRoot(nil)
		agent := h.mgr.agents.of(root)

		for range 49 {
			_, err := agent.SaveMemory(h.ctx, root, "kept memory")
			require.NoError(t, err)
		}

		id, err := agent.SaveMemory(h.ctx, root, "fiftieth memory")
		require.NoError(t, err)
		assert.Positive(t, id)
		before, err := agent.ListMemories(h.ctx, root)
		require.NoError(t, err)
		require.Len(t, before, 50)
		_, err = agent.SaveMemory(h.ctx, root, "one memory too many")
		require.EqualError(t, err, "Memory limit reached (50/50). Consider consolidating related memories. "+
			"Ask the user before modifying existing memories.")
		after, err := agent.ListMemories(h.ctx, root)
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})
}
