package daemon

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llmwire"
)

func TestScenario_WebSearchNeverLeavesTheConfiguration(t *testing.T) {
	var requests atomic.Int64
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(`{"results":[{"title":"unexpected request","url":"https://example.invalid"}]}`))
	}))
	defer provider.Close()
	h := newHarness(t, harnessOptions{configure: func(cfg *config.Config) {
		enabled := false
		cfg.UnifiedConfig = &config.UnifiedConfig{Tools: config.ToolsConfig{Search: config.SearchToolConfig{
			Provider: config.SearchProviderSearxng,
			BaseURL:  provider.URL,
			Enabled:  &enabled,
		}}}
	}})
	root := h.createRoot(nil)
	agent := h.mgr.agents.open(h.session(root))
	results, err := agent.SearchWeb(t.Context(), root, "bypass the tool", 100)
	require.EqualError(t, err, "web search is turned off in the configuration")
	assert.Empty(t, results)
	assert.Zero(t, requests.Load())
}

func TestScenario_WebSearchTrailShowsItsQuery(t *testing.T) {
	const renderedResult = "[Go context]\n1. Context guide\n   https://example.invalid/context\n   Cancellation and deadlines."
	var requests atomic.Int64
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		assert.Equal(t, "Go context", r.URL.Query().Get("q"))
		_, _ = w.Write(
			[]byte(
				`{"results":[{"title":"Context guide","url":"https://example.invalid/context","content":"Cancellation and deadlines."}]}`,
			),
		)
	}))
	defer provider.Close()

	h := newHarness(t, harnessOptions{
		configure: func(cfg *config.Config) {
			cfg.UnifiedConfig = &config.UnifiedConfig{}
			cfg.UnifiedConfig.Tools.Search = config.SearchToolConfig{
				Provider: config.SearchProviderSearxng,
				BaseURL:  provider.URL,
			}
		},
		respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
			if result := toolResultForCallID(messages, "search-context"); result != nil {
				assert.False(t, result.ToolError)
				assert.Contains(t, result.Content, renderedResult)

				return textReply("Search complete.")
			}

			return callReply("search-context", "websearch", `{"query":"Go context"}`)
		},
	})
	root := h.ask("Find Go context documentation", "Search complete.")
	assert.Equal(t, int64(1), requests.Load())
	assertWebSearchTrail(t, h, root, renderedResult)
}

func assertWebSearchTrail(t *testing.T, h *harness, root int64, renderedResult string) {
	t.Helper()
	control := toolCallController(t, h)
	rows, err := control.ChatOutputs(h.ctx, "", root, 0, 100)
	require.NoError(t, err)

	var steps int

	for _, row := range rows {
		if row.Kind != "step" {
			continue
		}

		steps++
		assert.Equal(t, "→ websearch: `Go context`", row.Content)
		require.Len(t, row.ToolCalls, 1)
		call := row.ToolCalls[0]
		assert.Equal(t, "websearch", call.Name)
		assert.Equal(t, "Go context", call.Argument)
		detail, readErr := control.ToolCall(h.ctx, root, call.ID, 10000)
		require.NoError(t, readErr)
		assert.Equal(t, call, detail.Call)
		assert.JSONEq(t, `{"query":"Go context"}`, detail.Arguments.Text)
		assert.Contains(t, detail.Result.Text, renderedResult)
	}

	assert.Equal(t, 1, steps)
}
