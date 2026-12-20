package agentserver

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool/builtin"
)

type protocolLedgerPayloads struct {
	schedule sessionwire.Schedule
	memory   sessionwire.Memory
	server   sessionwire.MCPServer
	listed   builtin.MCPServerEntry
	limits   sessionwire.BudgetLimits
	owner    *protocolLedgers
}

func TestLedgerPayloadsSurviveTheWire(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		t.Run(map[bool]string{false: "inprocess", true: "http"}[overHTTP], func(t *testing.T) {
			for _, filled := range []bool{false, true} {
				t.Run(map[bool]string{false: "zero", true: "filled"}[filled], func(t *testing.T) {
					payloads := newProtocolLedgerPayloads(t, filled)
					record := &sessionwire.SessionRecord{
						ID:        2,
						ProjectID: 7,
					}
					server := newProtocolLedgerServer(record, payloads.owner)
					server.OpenRun(record.ID, ModelChoice{Client: &protocolModel{}})
					client := agentclient.New(
						protocolTransport(t, server, overHTTP),
						openTestTree(t, server, record.ID),
					)
					assertScheduleAndMemoryPayloads(t, client, payloads)
					assertMCPPayloads(t, server, client, payloads)
					assertBudgetPayloads(t, server, client, payloads)
				})
			}
		})
	}
}

func newProtocolLedgerPayloads(t *testing.T, filled bool) protocolLedgerPayloads {
	t.Helper()
	payloads := protocolLedgerPayloads{owner: &protocolLedgers{found: true}}
	owner := payloads.owner

	if filled {
		for _, value := range []any{
			&payloads.schedule,
			&payloads.memory,
			&payloads.server,
			&payloads.listed,
			&payloads.limits,
			&owner.created,
			&owner.budget,
			&owner.change,
			&owner.pending,
		} {
			fillPayload(t, reflect.ValueOf(value).Elem())
		}
	}

	owner.schedules = []sessionwire.Schedule{payloads.schedule}
	owner.memories = []sessionwire.Memory{payloads.memory}
	owner.memoryID = payloads.memory.ID
	owner.globals = []sessionwire.MCPServer{listedServerDefinition(payloads.listed)}

	return payloads
}

func assertScheduleAndMemoryPayloads(t *testing.T, client *agentclient.Client, payloads protocolLedgerPayloads) {
	t.Helper()
	owner := payloads.owner
	schedules, err := client.ListSchedules(t.Context(), 2)
	require.NoError(t, err)
	assert.Equal(t, owner.schedules, schedules)
	created, err := client.AddRecurring(t.Context(), 2, "* * * * *", "work", false)
	require.NoError(t, err)
	assert.Equal(t, owner.created, created)
	wakeAt := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	created, err = client.AddSleep(t.Context(), 2, "sleep-call", wakeAt, "completed")
	require.NoError(t, err)
	assert.Equal(t, owner.created, created)
	pending, err := client.HasPendingBackgroundWait(t.Context(), 2)
	require.NoError(t, err)
	assert.Equal(t, owner.pending, pending)
	memories, err := client.ListMemories(t.Context(), 2)
	require.NoError(t, err)
	assert.Equal(t, owner.memories, memories)
	id, err := client.SaveMemory(t.Context(), 2, payloads.memory.Text)
	require.NoError(t, err)
	assert.Equal(t, owner.memoryID, id)
	assert.Equal(t, payloads.memory.Text, owner.recorded()[5].text)
	require.NoError(t, client.DeleteMemory(t.Context(), 2, payloads.memory.ID))
	assert.Equal(t, payloads.memory.ID, owner.recorded()[6].id)
}

func assertMCPPayloads(t *testing.T, server *Server, client *agentclient.Client, payloads protocolLedgerPayloads) {
	t.Helper()
	owner := payloads.owner
	owner.reset()
	want := payloads.server
	want.Enabled = true
	want.Revision = ""
	request := payloads.server
	request.Enabled = false
	request.Revision = "agent-owned-revision"
	server.openGrant(2, 1, "/config")
	_, err := client.AddMCPServer(t.Context(), 2, true, request)
	if request.Name == "" || request.Command == "" {
		require.EqualError(
			t,
			err,
			"mcp server name and command are required",
		)
		assert.Empty(t, owner.recorded())
	} else {
		require.NoError(t, err)
		assert.Equal(t, want, owner.recorded()[0].server)
		assert.Nil(t, owner.recorded()[0].project)
	}

	globals, project, err := client.ListMCPServers(t.Context(), 2)
	require.NoError(t, err)
	assert.Equal(t, []builtin.MCPServerEntry{payloads.listed}, globals)
	assert.Empty(t, project)
}

func assertBudgetPayloads(t *testing.T, server *Server, client *agentclient.Client, payloads protocolLedgerPayloads) {
	t.Helper()
	owner := payloads.owner
	owner.reset()
	current, found, err := client.GetBudget(t.Context(), 2)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, owner.budget, current)
	server.openGrant(2, 1, "/budget")
	changed, err := client.ArmBudget(t.Context(), 2, payloads.limits)
	require.NoError(t, err)
	assert.Equal(t, owner.change, changed)
	assert.Equal(t, payloads.limits, owner.recorded()[1].limits)
	server.openGrant(2, 2, "/budget")
	changed, err = client.ClearBudget(t.Context(), 2)
	require.NoError(t, err)
	assert.Equal(t, owner.change, changed)
	owner.found = false
	current, found, err = client.GetBudget(t.Context(), 2)
	require.NoError(t, err)
	assert.False(t, found)
	assert.Equal(t, sessionwire.Budget{}, current)
}

func listedServerDefinition(entry builtin.MCPServerEntry) sessionwire.MCPServer {
	definition := sessionwire.MCPServer{
		Name:    entry.Name,
		Command: entry.Command,
		Args:    entry.Args,
		Enabled: entry.Enabled,
	}

	if len(entry.EnvNames) > 0 {
		definition.Env = make(map[string]string, len(entry.EnvNames))
		for _, name := range entry.EnvNames {
			definition.Env[name] = "private-variable-value"
		}
	}

	return definition
}
