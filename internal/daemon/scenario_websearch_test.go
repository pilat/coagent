package daemon

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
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
