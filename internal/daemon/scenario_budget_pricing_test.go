package daemon

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llmwire"
)

func TestHarnessScenario_CostBudgetAfterASwitchToAnUnpricedModelIsRefused(t *testing.T) {
	cases := []struct {
		name   string
		limits string
		result string
		armed  bool
	}{
		{
			name:   "cost",
			limits: `"cost_usd":5`,
			result: "Error: execute tool set_budget: cost budget unavailable: the current model has no catalog pricing",
		},
		{
			name:   "duration",
			limits: `"duration":"1h"`,
			result: "Budget armed (generation 1).",
			armed:  true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var h *harness
			var root int64
			ready := make(chan struct{})
			switchErrors := make(chan error, 1)
			h = newHarness(t, harnessOptions{
				configure: func(cfg *config.Config) {
					cfg.Model = "priced"
					cfg.UnifiedConfig = &config.UnifiedConfig{Models: []config.ModelEntry{
						{ID: "priced", Pricing: &config.ModelPricing{}},
						{ID: "plain"},
					}}
				},
				respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
					<-ready
					if hasToolResultFor(messages, "set_budget") {
						return textReply("budget checked")
					}
					switchErrors <- h.store.UpdateSessionModel(h.ctx, root, "plain", "")
					return callReply("budget-after-switch", "set_budget", `{"action":"set",`+tc.limits+`}`)
				},
			})
			h.startInboxWake()
			var err error
			root, err = h.mgr.Send(h.ctx, h.projectID, "/budget five dollars", "priced", nil)
			require.NoError(t, err)
			close(ready)
			h.waitAnswer(root, "budget checked")
			require.NoError(t, <-switchErrors)
			assert.Equal(t, tc.result, lastToolResultContent(h.messages(root), "set_budget"))
			record, err := h.store.Get(h.ctx, root)
			if tc.armed {
				require.NoError(t, err)
				assert.Equal(t, budget.Released, record.State)
			} else {
				require.ErrorIs(t, err, budget.ErrNotFound)
			}
			receipts := h.countOutbox(root, func(content string) bool {
				return strings.HasPrefix(content, "Budget armed")
			})
			if tc.armed {
				assert.Equal(t, 1, receipts)
			} else {
				assert.Zero(t, receipts)
			}
		})
	}
}
