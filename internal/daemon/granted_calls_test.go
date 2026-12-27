package daemon

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
)

func TestGrantedCalls_AgreeWithTheToolsThatDeclareACommand(t *testing.T) {
	h := newConfigHarness(t)
	root := h.sessionID
	agent := h.agentClient(root)
	stack, err := builtin.BuildStack(h.ctx, builtin.StackConfig{
		ProjectID: h.projectID,
		SessionID: root,
		Tree: sessionwire.Tree{
			WorkDir: h.workDir(),
			Sandbox: &sessionwire.Sandbox{},
		},
		Loader:    loader.New(),
		Todo:      todo.New(),
		SentFiles: agent,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, stack.Close()) })
	registry := stack.Registry
	registry.Register(builtin.NewBudgetTool(agent, root, true))
	registry.Register(builtin.NewConfigRead(root, agent))
	registry.Register(builtin.NewConfigEdit(root, agent))

	for _, candidate := range builtin.NewMCPRegistryTools(agent, root, true) {
		registry.Register(candidate)
	}

	index, err := tool.ActivationIndex(registry)
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{
		tool.BudgetCommand: {tool.IDSetBudget},
		tool.ConfigCommand: {tool.IDConfigEdit, tool.IDMCPAdd, tool.IDMCPDisable, tool.IDMCPEnable, tool.IDMCPRemove},
	}, index)
	parameters := map[string]json.RawMessage{
		tool.IDSetBudget:  json.RawMessage(`{"action":"set","duration":"1m"}`),
		tool.IDConfigEdit: configEditArgs(configEditCandidate),
		tool.IDMCPAdd:     json.RawMessage(`{"name":"declared-add","scope":"project","command":"run"}`),
		tool.IDMCPRemove:  json.RawMessage(`{"name":"declared-remove","scope":"project"}`),
		tool.IDMCPEnable:  json.RawMessage(`{"name":"declared-enable","scope":"project"}`),
		tool.IDMCPDisable: json.RawMessage(`{"name":"declared-disable","scope":"project"}`),
	}

	for _, command := range []string{tool.BudgetCommand, tool.ConfigCommand} {
		for _, id := range index[command] {
			t.Run(id, func(t *testing.T) {
				_, err := agent.Commit(h.ctx, sessionwire.Commit{
					SessionID: root,
					ClosesRun: true,
				})
				require.NoError(t, err)
				if id == tool.IDMCPRemove || id == tool.IDMCPEnable || id == tool.IDMCPDisable {
					var p struct {
						Name string `json:"name"`
					}
					require.NoError(t, json.Unmarshal(parameters[id], &p))
					require.NoError(t, h.mgr.mcpStore.Add(h.ctx, &h.projectID, sessionwire.MCPServer{
						Name:    p.Name,
						Command: "run",
						Enabled: id != tool.IDMCPEnable,
					}))
				}

				ctx := tool.WithOpenCommand(tool.WithCallID(t.Context(), "declared-"+id), command)
				_, err = registry.Get(id).Execute(ctx, parameters[id])
				require.ErrorContains(t, err, sessionwire.CommandTurnRefusalText(command))
				grantAgentTurn(t, h.harness, root, command)
				result, err := registry.Get(id).Execute(ctx, parameters[id])
				require.NoError(t, err)
				require.NotNil(t, result)
				assert.Empty(t, result.DirectMessages)
			})
		}
	}
}
