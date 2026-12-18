package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

type modelRefusalCase struct {
	name, model, effort, want string
	prepare                   func(*harness, int64)
}

func TestSetModelConstructionRefusalsKeepTheirText(t *testing.T) {
	for _, tc := range modelConstructionRefusals() {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, harnessOptions{configure: func(cfg *config.Config) {
				cfg.UnifiedConfig = &config.UnifiedConfig{Models: []config.ModelEntry{
					reasoningModelEntry("fake-model", []string{"low", "high"}, "low"),
				}}
			}})
			root := h.createRoot(nil)
			before := h.session(root)
			tc.prepare(h, root)

			err := h.mgr.SetModel(h.ctx, root, tc.model, tc.effort)
			require.EqualError(t, err, tc.want)
			after := h.session(root)
			assert.Equal(t, before.Model, after.Model)
			assert.Equal(t, before.ReasoningLevel, after.ReasoningLevel)
		})
	}
}

func modelConstructionRefusals() []modelRefusalCase {
	return []modelRefusalCase{
		{
			name: "no models", model: "fake-model", want: "construct model fake-model: no models configured",
			prepare: func(h *harness, _ int64) { h.mgr.build.Config.UnifiedConfig = nil },
		},
		{
			name: "unknown model", model: "missing", want: "construct model missing: unknown model: missing",
			prepare: func(h *harness, _ int64) { h.mgr.models.entries = nil },
		},
		{
			name:    "refused effort",
			model:   "fake-model",
			effort:  "max",
			want:    `construct model fake-model: model fake-model does not accept reasoning level "max" (accepts: low, high)`,
			prepare: func(*harness, int64) {},
		},
		{
			name: "unknown agent", model: "fake-model", want: "construct model fake-model: unknown agent type: missing",
			prepare: func(h *harness, id int64) {
				_, err := h.db.ExecContext(h.ctx, `UPDATE sessions SET agent_type = 'missing' WHERE id = ?`, id)
				require.NoError(h.t, err)
			},
		},
	}
}
