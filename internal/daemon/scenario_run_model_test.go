package daemon

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestHarnessScenario_ABlocksSessionRunsOnTheModelThatIsShown(t *testing.T) {
	for _, removed := range []bool{false, true} {
		t.Run(map[bool]string{false: "configured", true: "removed"}[removed], func(t *testing.T) {
			var mu sync.Mutex
			var requests []providerRequest
			h := newHarness(t, harnessOptions{
				configure: withKnownModels([]string{"fake-model", "chosen"}),
				respond:   trivialRespond,
				observeRequest: func(request providerRequest) {
					mu.Lock()
					defer mu.Unlock()
					requests = append(requests, request)
				},
			})
			definition := onlyAsk("answer")
			definition.Blocks[0].AI.Model = "chosen"
			saved := h.savePipeline(definition)
			if removed {
				h.mgr.config.UnifiedConfig.Models = h.mgr.config.UnifiedConfig.Models[:1]
			}
			shown, err := h.mgr.pipelines.Pipeline(h.ctx, saved.ID)
			require.NoError(t, err)
			h.startInboxWake()
			id, err := h.mgr.StartRun(
				h.ctx,
				controllerapi.RunStart{PipelineID: saved.ID},
				controllerapi.StartedByOperator,
			)
			require.NoError(t, err)
			h.waitRun(id, controllerapi.RunSucceeded)
			assert.Equal(t, shown.Blocks[0].RunningModel, h.session(h.execution(id, "Ask").SessionID).Model)
			mu.Lock()
			defer mu.Unlock()
			require.NotEmpty(t, requests)
			for _, request := range requests {
				assert.Equal(t, shown.Blocks[0].RunningModel, request.Model)
			}
		})
	}
}
