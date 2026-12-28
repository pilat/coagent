package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/managerdiscovery"
)

func TestHarnessScenario_ThePipelineNamesTheModelARunStartsOn(t *testing.T) {
	h := newHarness(t, harnessOptions{
		respond: trivialRespond,
		configure: func(cfg *config.Config) {
			cfg.UnifiedConfig = &config.UnifiedConfig{Models: []config.ModelEntry{
				{ID: "first", ContextWindow: 200000},
				{ID: "second", ContextWindow: 200000},
			}}
		},
	})
	h.startInboxWake()
	id, err := h.mgr.CreateSession(h.ctx, h.projectID, "start", "", nil)
	require.NoError(t, err)
	h.waitAnswer(id, "done")

	projects, err := managerdiscovery.New(h.store, h.mgr.environments, h.mgr.config).ListRecentProjects(h.ctx)
	require.NoError(t, err)
	require.Len(t, projects.Projects, 1)
	assert.Equal(t, "first", h.session(id).Model)
	assert.Equal(t, []controllerapi.Block{{
		Kind:           controllerapi.BlockKindAI,
		StartCondition: controllerapi.StartConditionRunStarted,
		Model:          h.session(id).Model,
	}}, projects.Projects[0].Pipeline)
}
