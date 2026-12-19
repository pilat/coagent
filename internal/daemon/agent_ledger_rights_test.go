package daemon

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
	"github.com/pilat/coagent/internal/transcript"
)

type ledgerRightsFixture struct {
	*harness
	root           int64
	foreignRoot    int64
	foreignProject int64
	agent          builtin.Ledgers
	foreignAgent   builtin.Ledgers
}

func TestAgentLedgerCallsStayInsideTheirScope(t *testing.T) {
	h := newHarness(t, harnessOptions{memories: true})
	project, err := h.store.GetOrCreateProject(h.ctx, t.TempDir())
	require.NoError(t, err)
	root := h.createRoot(nil)
	foreign := sessionstoretest.BareRoot(t, h.db, project, "fake-model", "", nil)
	f := ledgerRightsFixture{
		harness:        h,
		root:           root,
		foreignRoot:    foreign,
		foreignProject: project,
		agent:          h.mgr.agents.of(root),
		foreignAgent:   h.mgr.agents.of(foreign),
	}
	t.Run("memory", f.checkMemories)
	t.Run("mcp registry", f.checkMCPServers)
	t.Run("schedules", f.checkSchedules)
	t.Run("budget", f.checkBudgets)
}

func (f ledgerRightsFixture) checkMemories(t *testing.T) {
	ownID, err := f.agent.SaveMemory(f.ctx, f.root, "own memory")
	require.NoError(t, err)
	foreignID, err := f.foreignAgent.SaveMemory(f.ctx, f.foreignRoot, "foreign memory")
	require.NoError(t, err)
	before, err := f.mgr.build.MemoryStore.ListMemoryTexts(f.ctx, f.foreignProject)
	require.NoError(t, err)
	err = f.agent.DeleteMemory(f.ctx, f.root, foreignID)
	require.EqualError(t, err, fmt.Sprintf("memory %d not found", foreignID))
	after, err := f.mgr.build.MemoryStore.ListMemoryTexts(f.ctx, f.foreignProject)
	require.NoError(t, err)
	assert.Equal(t, before, after)
	listed, err := f.agent.ListMemories(f.ctx, f.root)
	require.NoError(t, err)
	assert.Equal(t, []sessionwire.Memory{{
		ID:   ownID,
		Text: "own memory",
	}}, listed)
	err = f.agent.DeleteMemory(f.ctx, f.foreignRoot, foreignID)
	require.EqualError(t, err, fmt.Sprintf("session %d is outside this agent's tree", f.foreignRoot))
	after, err = f.mgr.build.MemoryStore.ListMemoryTexts(f.ctx, f.foreignProject)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func (f ledgerRightsFixture) checkMCPServers(t *testing.T) {
	server := sessionwire.MCPServer{
		Name:    "shared-name",
		Command: "foreign-command",
		Env:     map[string]string{"PRIVATE": "foreign-value"},
	}
	grantAgentTurn(t, f.harness, f.foreignRoot, tool.ConfigCommand)
	_, err := f.foreignAgent.AddMCPServer(f.ctx, f.foreignRoot, "foreign-add", false, server)
	require.NoError(t, err)
	_, before, err := f.mgr.mcpStore.ListAll(f.ctx, f.foreignProject)
	require.NoError(t, err)
	unchanged := func() {
		_, after, loadErr := f.mgr.mcpStore.ListAll(f.ctx, f.foreignProject)
		require.NoError(t, loadErr)
		assert.Equal(t, before, after)
	}
	grantAgentTurn(t, f.harness, f.root, tool.ConfigCommand)
	_, err = f.agent.RemoveMCPServer(f.ctx, f.root, "missing-remove", false, server.Name)
	require.EqualError(t, err, `mcp server not found: "shared-name" in project scope`)
	unchanged()
	grantAgentTurn(t, f.harness, f.root, tool.ConfigCommand)
	_, err = f.agent.SetMCPServerEnabled(f.ctx, f.root, "missing-disable", false, server.Name, false)
	require.EqualError(t, err, `mcp server not found: "shared-name" in project scope`)
	unchanged()
	globals, project, err := f.agent.ListMCPServers(f.ctx, f.root)
	require.NoError(t, err)
	assert.Empty(t, globals)
	assert.Empty(t, project)
	server.Command = "own-command"
	server.Env = nil
	grantAgentTurn(t, f.harness, f.root, tool.ConfigCommand)
	_, err = f.agent.AddMCPServer(f.ctx, f.root, "own-add", false, server)
	require.NoError(t, err)
	grantAgentTurn(t, f.harness, f.root, tool.ConfigCommand)
	_, err = f.agent.SetMCPServerEnabled(f.ctx, f.root, "own-disable", false, server.Name, false)
	require.NoError(t, err)
	unchanged()
	_, project, err = f.agent.ListMCPServers(f.ctx, f.root)
	require.NoError(t, err)
	require.Len(t, project, 1)
	assert.Equal(t, "own-command", project[0].Command)
	assert.False(t, project[0].Enabled)
	grantAgentTurn(t, f.harness, f.root, tool.ConfigCommand)
	_, err = f.agent.RemoveMCPServer(f.ctx, f.root, "own-remove", false, server.Name)
	require.NoError(t, err)
	unchanged()
}

func (f ledgerRightsFixture) checkSchedules(t *testing.T) {
	foreign, err := f.foreignAgent.AddRecurring(f.ctx, f.foreignRoot, "0 9 * * *", "foreign work", false)
	require.NoError(t, err)
	child := f.createUnlinkedChild(f.root)
	calls, err := json.Marshal([]llmwire.ToolCall{{
		ID:        "child-sleep",
		Name:      tool.IDSleep,
		Arguments: json.RawMessage(`{"duration":"1h"}`),
	}})
	require.NoError(t, err)
	status := sessionwire.SessionStatusSuspended
	_, err = f.store.Commit(f.ctx, sessionwire.Commit{
		SessionID: child,
		Messages: []*transcript.Message{{
			Role:      llmwire.RoleAssistant,
			ToolCalls: calls,
		}},
		State: sessionwire.StatePatch{Status: &status},
	})
	require.NoError(t, err)
	sleep, err := f.agent.AddSleep(f.ctx, child, "child-sleep", time.Now().Add(time.Hour), "wake child")
	require.NoError(t, err)
	foreignBefore, err := f.schedules.ListSchedules(f.ctx, f.foreignRoot)
	require.NoError(t, err)
	childBefore, err := f.schedules.ListSchedules(f.ctx, child)
	require.NoError(t, err)
	unchanged := func() {
		foreignAfter, loadErr := f.schedules.ListSchedules(f.ctx, f.foreignRoot)
		require.NoError(t, loadErr)
		assert.Equal(t, foreignBefore, foreignAfter)
		childAfter, loadErr := f.schedules.ListSchedules(f.ctx, child)
		require.NoError(t, loadErr)
		assert.Equal(t, childBefore, childAfter)
	}
	for _, id := range []int64{foreign.ID, sleep.ID} {
		err = f.agent.RemoveSchedule(f.ctx, f.root, id)
		require.EqualError(t, err, fmt.Sprintf("remove schedule: schedule %d not found", id))
		unchanged()
	}
	err = f.agent.RemoveSchedule(f.ctx, child, sleep.ID)
	require.EqualError(t, err, fmt.Sprintf("session %d is a subagent", child))
	unchanged()
	pending, err := f.schedules.CallPending(f.ctx, child, "child-sleep")
	require.NoError(t, err)
	assert.True(t, pending)
}

func (f ledgerRightsFixture) checkBudgets(t *testing.T) {
	foreignDuration := 2 * time.Hour
	grantAgentTurn(t, f.harness, f.foreignRoot, tool.BudgetCommand)
	_, err := f.foreignAgent.ArmBudget(f.ctx, f.foreignRoot, "foreign-arm", sessionwire.BudgetLimits{
		Duration: &foreignDuration,
	})
	require.NoError(t, err)
	before, err := f.store.Get(f.ctx, f.foreignRoot)
	require.NoError(t, err)
	unchanged := func() {
		after, loadErr := f.store.Get(f.ctx, f.foreignRoot)
		require.NoError(t, loadErr)
		assert.Equal(t, before, after)
	}
	_, _, err = f.agent.GetBudget(f.ctx, f.foreignRoot)
	want := fmt.Sprintf("session %d is outside this agent's tree", f.foreignRoot)
	require.EqualError(t, err, want)
	unchanged()
	_, err = f.agent.ArmBudget(f.ctx, f.foreignRoot, "foreign-denied", sessionwire.BudgetLimits{
		Duration: &foreignDuration,
	})
	require.EqualError(t, err, want)
	unchanged()
	_, err = f.agent.ClearBudget(f.ctx, f.foreignRoot, "foreign-clear-denied")
	require.EqualError(t, err, want)
	unchanged()
	_, exists, err := f.agent.GetBudget(f.ctx, f.root)
	require.NoError(t, err)
	assert.False(t, exists)
	ownDuration := time.Hour
	grantAgentTurn(t, f.harness, f.root, tool.BudgetCommand)
	armed, err := f.agent.ArmBudget(f.ctx, f.root, "own-arm", sessionwire.BudgetLimits{
		Duration: &ownDuration,
	})
	require.NoError(t, err)
	assert.Equal(t, "armed", armed.Budget.State)
	unchanged()
	grantAgentTurn(t, f.harness, f.root, tool.BudgetCommand)
	cleared, err := f.agent.ClearBudget(f.ctx, f.root, "own-clear")
	require.NoError(t, err)
	assert.Equal(t, "released", cleared.Budget.State)
	unchanged()
	own, err := f.store.Get(f.ctx, f.root)
	require.NoError(t, err)
	require.NotNil(t, own.DurationSeconds)
	assert.Equal(t, int64(3600), *own.DurationSeconds)
}
