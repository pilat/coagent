package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/mcpstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

const testSessionID int64 = 1

var (
	configTurnTools = []string{tool.IDConfigEdit, tool.IDMCPAdd, tool.IDMCPDisable, tool.IDMCPEnable, tool.IDMCPRemove}

	registryMutations = []struct{ id, params string }{
		{tool.IDMCPAdd, `{"name":"added","scope":"project","command":"run"}`},
		{tool.IDMCPRemove, `{"name":"seeded","scope":"project"}`},
		{tool.IDMCPEnable, `{"name":"seeded","scope":"project"}`},
		{tool.IDMCPDisable, `{"name":"seeded","scope":"project"}`},
	}
)

// configTurn is the context a root's /config turn hands every call.
func configTurn() context.Context {
	return tool.WithActivationGrant(context.Background(), tool.ActivationGrant{
		SessionID: testSessionID, InputID: 3, ToolIDs: configTurnTools, Command: "/config",
	})
}

func newMCPToolSet(t *testing.T) (map[string]tool.Tool, mcpstore.Store, int64) {
	t.Helper()
	f := newLedgerFixture(t.Context(), t)
	require.Equal(t, testSessionID, f.rootID)
	tools := make(map[string]tool.Tool)
	for _, tl := range NewMCPRegistryTools(f.ledgers, f.rootID, true) {
		tools[tl.ID()] = tl
	}

	return tools, f.ledgers.registry, f.projectID
}

func run(t *testing.T, tl tool.Tool, params string) (*tool.Result, error) {
	t.Helper()

	return tl.Execute(configTurn(), json.RawMessage(params))
}

func seedRegistryRow(t *testing.T, store mcpstore.Store, projectID int64, mutation string) {
	t.Helper()

	seeded := sessionwire.MCPServer{Name: "seeded", Command: "run", Enabled: mutation != tool.IDMCPEnable}
	require.NoError(t, store.Add(context.Background(), &projectID, seeded))
}

func TestMCPAddWritesToTheRequestedScope(t *testing.T) {
	tools, store, projectID := newMCPToolSet(t)
	ctx := context.Background()

	res, err := run(t, tools[tool.IDMCPAdd],
		`{"name":"tavily","scope":"project","command":"npx","args":["-y","tavily-mcp"],
		  "env":{"TAVILY_API_KEY":"${TAVILY_KEY}"}}`)
	require.NoError(t, err)
	assert.Contains(t, res.Output, "next run")

	_, err = run(t, tools[tool.IDMCPAdd], `{"name":"ddg","scope":"global","command":"ddg-mcp"}`)
	require.NoError(t, err)

	globals, project, err := store.ListAll(ctx, projectID)
	require.NoError(t, err)
	require.Len(t, globals, 1)
	require.Len(t, project, 1)
	assert.Equal(t, "ddg", globals[0].Name)
	assert.Equal(t, "tavily", project[0].Name)
	assert.Equal(t, map[string]string{"TAVILY_API_KEY": "${TAVILY_KEY}"}, project[0].Env,
		"references are stored literally and resolved at acquire time")
}

// A model-added server persists across sessions and its skills carry operator
// trust, so every registry mutation needs the human's /config turn.
func TestMCPRegistryMutationsRequireAConfigTurn(t *testing.T) {
	for _, tc := range registryMutations {
		t.Run(tc.id, func(t *testing.T) {
			tools, store, projectID := newMCPToolSet(t)
			ctx := context.Background()
			seedRegistryRow(t, store, projectID, tc.id)
			_, before, err := store.ListAll(ctx, projectID)
			require.NoError(t, err)

			_, err = tools[tc.id].Execute(ctx, json.RawMessage(tc.params))
			require.EqualError(t, err, "This change requires a current user message beginning with /config.")

			_, after, err := store.ListAll(ctx, projectID)
			require.NoError(t, err)
			assert.Equal(t, before, after, "a refused call leaves the registry unchanged")
		})
	}
}

// The grant must be this session's /config grant naming the tool, as for config_edit.
func TestMCPRegistryMutationsRunUnderTheirSessionsConfigGrant(t *testing.T) {
	for _, tc := range registryMutations {
		t.Run(tc.id, func(t *testing.T) {
			tools, store, projectID := newMCPToolSet(t)
			seedRegistryRow(t, store, projectID, tc.id)
			declarer, ok := tools[tc.id].(tool.ActivationDeclarer)
			require.True(t, ok)
			assert.Equal(t, []string{"/config"}, declarer.ActivationCommands())
			assert.Contains(t, declarer.Description(), "begins with /config")
			assert.Contains(t, declarer.Description(), "ask the user to send one")

			for _, grant := range []tool.ActivationGrant{
				{SessionID: testSessionID + 1, ToolIDs: configTurnTools, Command: "/config"},
				{SessionID: testSessionID, ToolIDs: configTurnTools, Command: "/budget"},
				{SessionID: testSessionID, ToolIDs: []string{tool.IDConfigEdit}, Command: "/config"},
			} {
				foreign := tool.WithActivationGrant(context.Background(), grant)
				_, err := tools[tc.id].Execute(foreign, json.RawMessage(tc.params))
				require.EqualError(t, err, noConfigActivationMessage, "grant %+v must not authorize", grant)
			}

			res, err := run(t, tools[tc.id], tc.params)
			require.NoError(t, err)
			assert.Equal(t, []string{res.Output}, res.DirectMessages, "the user's receipt spends the grant")
		})
	}
}

func TestMCPListNeedsNoConfigTurn(t *testing.T) {
	tools, _, _ := newMCPToolSet(t)

	_, declares := tools[tool.IDMCPList].(tool.ActivationDeclarer)
	assert.False(t, declares, "mcp_list opens no /config route")
	res, err := tools[tool.IDMCPList].Execute(context.Background(), json.RawMessage(`{}`))
	require.NoError(t, err)
	assert.Contains(t, res.Output, "Global:")
	assert.Empty(t, res.DirectMessages)
}

func TestMCPAddRejectsBadInput(t *testing.T) {
	tools, _, _ := newMCPToolSet(t)

	tests := []struct {
		name    string
		params  string
		wantErr string
	}{
		{name: "unknown scope", params: `{"name":"x","scope":"everywhere","command":"run"}`, wantErr: "scope must be"},
		{name: "missing scope", params: `{"name":"x","command":"run"}`, wantErr: "scope must be"},
		{name: "missing name", params: `{"scope":"global","command":"run"}`, wantErr: "required"},
		{name: "missing command", params: `{"name":"x","scope":"global"}`, wantErr: "required"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := run(t, tools[tool.IDMCPAdd], tt.params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestMCPAddRejectsDuplicateInSameScope(t *testing.T) {
	tools, _, _ := newMCPToolSet(t)

	_, err := run(t, tools[tool.IDMCPAdd], `{"name":"dup","scope":"global","command":"run"}`)
	require.NoError(t, err)

	_, err = run(t, tools[tool.IDMCPAdd], `{"name":"dup","scope":"global","command":"run"}`)
	require.EqualError(t, err, `add mcp server: mcp server already exists: "dup" in global scope`)

	// Shadowing a global with a project row is the documented override.
	_, err = run(t, tools[tool.IDMCPAdd], `{"name":"dup","scope":"project","command":"run"}`)
	require.NoError(t, err)
}

func TestMCPRegistryMutationsApplyOnNextRun(t *testing.T) {
	tools, store, projectID := newMCPToolSet(t)
	ctx := context.Background()

	_, err := run(t, tools[tool.IDMCPAdd], `{"name":"tavily","scope":"global","command":"run"}`)
	require.NoError(t, err)
	global, _, err := store.ListAll(ctx, projectID)
	require.NoError(t, err)
	require.Len(t, global, 1)
	assert.True(t, global[0].Enabled)

	_, err = run(t, tools[tool.IDMCPDisable], `{"name":"tavily","scope":"global"}`)
	require.NoError(t, err)
	global, _, err = store.ListAll(ctx, projectID)
	require.NoError(t, err)
	require.Len(t, global, 1)
	assert.False(t, global[0].Enabled)

	_, err = run(t, tools[tool.IDMCPEnable], `{"name":"tavily","scope":"global"}`)
	require.NoError(t, err)
	global, _, err = store.ListAll(ctx, projectID)
	require.NoError(t, err)
	require.Len(t, global, 1)
	assert.True(t, global[0].Enabled)

	_, err = run(t, tools[tool.IDMCPRemove], `{"name":"tavily","scope":"global"}`)
	require.NoError(t, err)
	global, _, err = store.ListAll(ctx, projectID)
	require.NoError(t, err)
	assert.Empty(t, global)
}

func TestMCPFailedMutationLeavesRegistryUnchanged(t *testing.T) {
	tools, store, projectID := newMCPToolSet(t)

	_, err := run(t, tools[tool.IDMCPDisable], `{"name":"ghost","scope":"global"}`)
	require.EqualError(t, err, `disable mcp server: mcp server not found: "ghost" in global scope`)
	global, project, err := store.ListAll(context.Background(), projectID)
	require.NoError(t, err)
	assert.Empty(t, global)
	assert.Empty(t, project)
}

func TestMCPMutationsOnTheWrongScopeSayWhereItLives(t *testing.T) {
	tools, _, _ := newMCPToolSet(t)

	_, err := run(t, tools[tool.IDMCPAdd], `{"name":"only-global","scope":"global","command":"run"}`)
	require.NoError(t, err)

	for _, id := range []string{tool.IDMCPRemove, tool.IDMCPDisable, tool.IDMCPEnable} {
		t.Run(id, func(t *testing.T) {
			_, err := run(t, tools[id], `{"name":"only-global","scope":"project"}`)
			require.EqualError(t, err, fmt.Sprintf(
				`%s mcp server: mcp server not found: "only-global" in project scope (it exists in global scope)`,
				strings.TrimPrefix(id, "mcp_"),
			))
		})
	}
}

func TestMCPListShowsBothScopesAndStatusWithoutEnvValues(t *testing.T) {
	tools, _, _ := newMCPToolSet(t)

	_, err := run(t, tools[tool.IDMCPAdd],
		`{"name":"tavily","scope":"project","command":"npx","args":["-y","tavily-mcp"],
		  "env":{"TAVILY_API_KEY":"super-secret-value"}}`)
	require.NoError(t, err)

	_, err = run(t, tools[tool.IDMCPAdd], `{"name":"ddg","scope":"global","command":"ddg-mcp"}`)
	require.NoError(t, err)
	_, err = run(t, tools[tool.IDMCPDisable], `{"name":"ddg","scope":"global"}`)
	require.NoError(t, err)

	res, err := run(t, tools[tool.IDMCPList], `{}`)
	require.NoError(t, err)

	assert.Contains(t, res.Output, "ddg [disabled]: ddg-mcp")
	assert.Contains(t, res.Output, "tavily [enabled]: npx -y tavily-mcp")
	assert.Contains(t, res.Output, "env: TAVILY_API_KEY")
	assert.NotContains(t, res.Output, "super-secret-value", "env values must never be rendered")
}

func TestMCPListOnAnEmptyRegistry(t *testing.T) {
	tools, _, _ := newMCPToolSet(t)

	res, err := run(t, tools[tool.IDMCPList], `{}`)
	require.NoError(t, err)
	assert.Contains(t, res.Output, "Global:\n  (none)")
	assert.Contains(t, res.Output, "This project:\n  (none)")
}

func TestMCPProjectScopeNeedsAProject(t *testing.T) {
	tools := make(map[string]tool.Tool)
	for _, tl := range NewMCPRegistryTools(&fakeRegistryStore{}, testSessionID, false) {
		tools[tl.ID()] = tl
	}

	_, err := run(t, tools[tool.IDMCPAdd], `{"name":"x","scope":"project","command":"run"}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no project")
}

// Every tool schema is a hand-written JSON literal with interpolated descriptions,
// so a malformed one would only surface as a provider 400 at runtime.
func TestMCPToolSchemasAreValidJSON(t *testing.T) {
	for _, tl := range NewMCPRegistryTools(&fakeRegistryStore{}, testSessionID, true) {
		t.Run(tl.ID(), func(t *testing.T) {
			var schema map[string]any
			require.NoError(t, json.Unmarshal(tl.Parameters(), &schema))
			assert.Equal(t, "object", schema["type"])
			assert.NotEmpty(t, tl.Description())
		})
	}
}

type fakeRegistryStore struct{ MCPRegistry }

func TestRevisionIsAbsentFromMCPList(t *testing.T) {
	t.Parallel()
	tools, store, projectID := newMCPToolSet(t)
	require.NoError(
		t,
		store.Add(
			context.Background(),
			&projectID,
			sessionwire.MCPServer{Name: "alpha", Command: "run", Enabled: true},
		),
	)
	_, project, err := store.ListAll(context.Background(), projectID)
	require.NoError(t, err)
	require.Len(t, project, 1)
	revision := project[0].Revision
	require.NotEmpty(t, revision)
	result, err := run(t, tools[tool.IDMCPList], `{}`)
	require.NoError(t, err)
	assert.NotContains(t, result.Output, revision)
	assert.NotContains(t, result.Output, "revision")
}
