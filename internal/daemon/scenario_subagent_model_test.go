package daemon

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestSpawn_ServerSettlesTheModel(t *testing.T) {
	cases := []struct {
		name       string
		model      string
		typeModel  string
		agentType  string
		browser    *config.BrowserConfig
		effort     string
		armed      bool
		wantModel  string
		wantEffort string
		wantError  string
	}{
		{
			name:       "explicit tagged model",
			model:      "fast",
			wantModel:  "fast",
			wantEffort: "high",
		},
		{
			name:       "explicit model beats type model",
			model:      "fast",
			typeModel:  "plain",
			wantModel:  "fast",
			wantEffort: "high",
		},
		{
			name:      "explicit untagged model",
			model:     "plain",
			wantError: `guard child spawn: model "plain" is not an advertised tagged subagent candidate`,
		},
		{
			name:       "configured untagged type model",
			typeModel:  "plain",
			wantModel:  "plain",
			wantEffort: "high",
		},
		{
			name:       "unconfigured type model inherits parent",
			typeModel:  "removed",
			wantModel:  "fake-model",
			wantEffort: "high",
		},
		{
			name:       "browser pin overrides model and effort",
			model:      "fast",
			agentType:  "browser",
			browser:    &config.BrowserConfig{Model: "cheap", Effort: "low"},
			effort:     "high",
			wantModel:  "cheap",
			wantEffort: "low",
		},
		{
			name:       "browser pin without effort ignores call effort",
			model:      "fast",
			agentType:  "browser",
			browser:    &config.BrowserConfig{Model: "cheap"},
			effort:     "low",
			wantModel:  "cheap",
			wantEffort: "high",
		},
		{
			name:       "unpinned browser accepts explicit model",
			model:      "fast",
			agentType:  "browser",
			wantModel:  "fast",
			wantEffort: "high",
		},
		{
			name:      "armed tree refuses unpriced type model",
			typeModel: "plain",
			armed:     true,
			wantError: "guard child spawn: cannot spawn an armed budget tree onto a model without catalog pricing",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, harnessOptions{
				respond: trivialRespond,
				configure: func(cfg *config.Config) {
					withSubagentModelCandidates(cfg)
					cfg.UnifiedConfig.Browser = tc.browser
				},
			})
			parent := sessionstoretest.BareRoot(t, h.db, h.projectID, "fake-model", "high", nil)
			if tc.armed {
				limit := 1.0
				_, err := h.store.Arm(h.ctx, budget.Mutation{
					RootSessionID: parent,
					ToolCallID:    "arm-model-test",
					CostLimitUSD:  &limit,
					Receipt:       "armed",
				})
				require.NoError(t, err)
			}
			agentType := tc.agentType
			if agentType == "" {
				agentType = "general"
			}
			before := subagentModelSessionCount(t, h)
			child, err := h.mgr.Spawn(h.ctx, sessionwire.SubagentSpawn{
				ParentID:       parent,
				AgentType:      agentType,
				AgentModel:     tc.typeModel,
				Prompt:         "model choice work",
				Model:          tc.model,
				ReasoningLevel: tc.effort,
				TaskCallID:     "server-model",
			})
			if tc.wantError != "" {
				require.EqualError(t, err, tc.wantError)
				assert.Equal(t, before, subagentModelSessionCount(t, h))
				return
			}
			require.NoError(t, err)
			record := h.session(child.ChildID)
			assert.Equal(t, tc.wantModel, record.Model)
			assert.Equal(t, tc.wantEffort, record.ReasoningLevel)
		})
	}
}

func TestHarnessScenario_TaskAdvertisesOnlyTaggedModels(t *testing.T) {
	var mu sync.Mutex
	var requests []providerRequest
	h := newHarness(t, harnessOptions{
		respond:   trivialRespond,
		configure: withSubagentModelCandidates,
		observeRequest: func(request providerRequest) {
			mu.Lock()
			requests = append(requests, request)
			mu.Unlock()
		},
	})
	root := h.send("show available task tools", nil)
	h.waitAnswer(root, "done")
	mu.Lock()
	captured := append([]providerRequest(nil), requests...)
	mu.Unlock()
	require.NotEmpty(t, captured)
	for _, schema := range captured[0].Tools {
		if schema.Function.Name != tool.IDTask {
			continue
		}
		assert.Contains(t, schema.Function.Description, "- fast: Fast (tags: quick, coding)")
		assert.NotContains(t, schema.Function.Description, "plain")
		assert.NotContains(t, schema.Function.Description, "cheap")
		return
	}
	t.Fatal("task tool was not offered")
}

func withSubagentModelCandidates(cfg *config.Config) {
	cfg.UnifiedConfig = &config.UnifiedConfig{}
	for _, id := range []string{"fake-model", "fast", "plain", "cheap"} {
		entry := reasoningModelEntry(id, []string{"low", "high"}, "low")
		if id != "plain" {
			entry.Pricing = &config.ModelPricing{}
		}
		if id == "fast" {
			entry.Name = "Fast"
			entry.Tags = []string{"quick", "coding"}
		}
		cfg.UnifiedConfig.Models = append(cfg.UnifiedConfig.Models, entry)
	}
}

func subagentModelSessionCount(t *testing.T, h *harness) int {
	t.Helper()
	var count int
	require.NoError(t, h.db.QueryRowContext(h.ctx, "SELECT count(*) FROM sessions").Scan(&count))
	return count
}
