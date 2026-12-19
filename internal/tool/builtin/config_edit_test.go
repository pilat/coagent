package builtin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

type fakeConfiguration struct {
	result  sessionwire.ConfigEdit
	called  bool
	applied bool
}

func (f *fakeConfiguration) ReadConfig(context.Context, int64) (string, error) {
	return "", nil
}

func (f *fakeConfiguration) EditConfig(context.Context, int64, string) (sessionwire.ConfigEdit, error) {
	f.called = true
	f.applied = f.result.Refusal == ""
	return f.result, nil
}

func newConfigEditFixture() (*configEditTool, *fakeConfiguration, *bool) {
	configuration := &fakeConfiguration{
		result: sessionwire.ConfigEdit{Summary: "replace"},
	}
	return &configEditTool{edit: configuration.EditConfig, sessionID: 7}, configuration, &configuration.applied
}

func TestConfigEditTool_DeclaresExactCommandAndDeterministicSchema(t *testing.T) {
	t.Parallel()

	tl, _, _ := newConfigEditFixture()

	declarer, ok := tool.Tool(tl).(tool.ActivationDeclarer)
	require.True(t, ok)
	assert.Equal(t, []string{"/config"}, declarer.ActivationCommands())

	assert.Equal(t, tool.IDConfigEdit, tl.ID())
	first := tl.Parameters()
	second := tl.Parameters()
	assert.Equal(t, string(first), string(second), "schema must be deterministic")
	assert.NotEmpty(t, tl.Description())
}

func TestConfigEditTool_RequiresCurrentConfigGrant(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	tl, configuration, applied := newConfigEditFixture()

	params := mustJSON(t, map[string]any{"document": "providers: {}"})

	_, err := tl.Execute(ctx, params)
	require.EqualError(t, err, noConfigActivationMessage)
	assert.False(t, configuration.called)
	assert.False(t, *applied, "no apply starts without a grant")

	grant := tool.ActivationGrant{SessionID: 7, InputID: 3, ToolIDs: []string{tool.IDConfigEdit}, Command: "/config"}
	authoredCtx := func() context.Context {
		return tool.WithActivationGrant(tool.WithCallID(ctx, "call-1"), grant)
	}

	result, err := tl.Execute(authoredCtx(), params)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Contains(t, result.Output, "Config applied")
	assert.Equal(t, []string{"Config applied — the daemon restarts to load it."}, result.DirectMessages)
	assert.True(t, configuration.called)
	assert.True(t, *applied)
}

func TestConfigEditTool_RejectsForeignGrants(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	tl, configuration, applied := newConfigEditFixture()
	params := mustJSON(t, map[string]any{"document": "providers: {}"})

	refused := []tool.ActivationGrant{
		{SessionID: 7, InputID: 3, ToolIDs: []string{"set_budget"}, Command: "/budget"},
		{SessionID: 7, InputID: 3, ToolIDs: []string{tool.IDConfigEdit}, Command: "/configx"},
		{SessionID: 8, InputID: 3, ToolIDs: []string{tool.IDConfigEdit}, Command: "/config"},
	}

	for _, grant := range refused {
		authored := tool.WithActivationGrant(tool.WithCallID(ctx, "call-1"), grant)
		_, err := tl.Execute(authored, params)
		require.EqualError(t, err, noConfigActivationMessage, "grant %+v must not authorize", grant)
	}

	assert.False(t, configuration.called)
	assert.False(t, *applied)
}

func TestConfigEditTool_InvalidCandidateReturnsOrdinaryError(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	tl, configuration, applied := newConfigEditFixture()
	configuration.result = sessionwire.ConfigEdit{Refusal: "parsing config file: bad yaml"}

	authored := tool.WithActivationGrant(tool.WithCallID(ctx, "call-1"),
		tool.ActivationGrant{SessionID: 7, InputID: 3, ToolIDs: []string{tool.IDConfigEdit}, Command: "/config"})

	_, err := tl.Execute(authored, mustJSON(t, map[string]any{"document": "bad: [yaml"}))
	require.EqualError(t, err, "parsing config file: bad yaml\n"+RefusalReminder)
	assert.True(t, configuration.called)
	assert.False(t, *applied, "a rejected candidate never reaches the apply callback")
}

// A model that sent only its change wiped the rest of a live config, so the
// whole-document rule must be stated wherever the model composes the document.
func TestConfigEditTool_StatesWholeDocumentReplacementWhereTheModelDecides(t *testing.T) {
	t.Parallel()

	tl, _, _ := newConfigEditFixture()

	var schema struct {
		Properties struct {
			Document struct {
				Description string `json:"description"`
			} `json:"document"`
		} `json:"properties"`
	}
	require.NoError(t, json.Unmarshal(tl.Parameters(), &schema), "schema must stay valid JSON")

	surfaces := map[string]string{
		"description": tl.Description(),
		"parameter":   schema.Properties.Document.Description,
	}
	for name, text := range surfaces {
		for _, want := range []string{
			"~/.coagent/config.yaml",
			"replaces the entire configuration",
			"Never",
			"fragment",
		} {
			assert.Contains(t, strings.ToLower(text), strings.ToLower(want), "%s: %s", name, want)
		}
		assert.Regexp(t, `(?i)(missing from it|omitted here) is deleted`, text, name)
	}

	for _, want := range []string{
		"not a patch or merge",
		"First read the current file with config_read",
		"change only what the user asked for",
		"every untouched section copied verbatim",
		"providers, models, managers, marketplaces, sandbox",
		"stop and ask the operator for it",
	} {
		assert.Contains(t, tl.Description(), want)
	}

	assert.Contains(t, RefusalReminder, "~/.coagent/config.yaml")
	assert.Contains(t, RefusalReminder, "every section you were not asked to change")
}

func TestConfigEditTool_MissingDocumentParameter(t *testing.T) {
	t.Parallel()

	tl, configuration, _ := newConfigEditFixture()

	authored := tool.WithActivationGrant(tool.WithCallID(context.Background(), "call-1"),
		tool.ActivationGrant{SessionID: 7, InputID: 3, ToolIDs: []string{tool.IDConfigEdit}, Command: "/config"})

	_, err := tl.Execute(authored, mustJSON(t, map[string]any{}))
	require.Error(t, err)
	assert.False(t, configuration.called)
}

func TestConfigEditTool_CommitRefusalIncludesWholeDocumentReminder(t *testing.T) {
	t.Parallel()
	tl, configuration, _ := newConfigEditFixture()
	configuration.result = sessionwire.ConfigEdit{Refusal: "Config change rejected — write refused"}
	ctx := tool.WithActivationGrant(tool.WithCallID(t.Context(), "call-1"), tool.ActivationGrant{
		SessionID: 7,
		ToolIDs:   []string{tool.IDConfigEdit},
		Command:   tool.ConfigCommand,
	})
	_, err := tl.Execute(ctx, mustJSON(t, map[string]any{"document": "providers: {}"}))
	require.EqualError(t, err, configuration.result.Refusal+"\n"+RefusalReminder)
}
