package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBlockModel_SettlesDefaultsWithoutChangingWhatWasWritten(t *testing.T) {
	t.Parallel()
	cfg := &Config{UnifiedConfig: &UnifiedConfig{Models: []ModelEntry{
		{ID: "first", EffortLevels: []string{"low", "high"}, DefaultEffort: "low"},
		{ID: "second", EffortLevels: []string{"high"}, DefaultEffort: "high"},
		{ID: "plain"},
	}}}
	for _, test := range []struct {
		name       string
		model      string
		effort     string
		wantModel  string
		wantEffort string
	}{
		{name: "defaults", wantModel: "first", wantEffort: "low"},
		{name: "explicit", model: "second", effort: "high", wantModel: "second", wantEffort: "high"},
		{name: "effort removed", model: "second", effort: "low", wantModel: "second", wantEffort: "high"},
		{name: "model removed", model: "gone", effort: "high", wantModel: "first", wantEffort: "high"},
		{name: "plain", model: "plain", effort: "high", wantModel: "plain"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			model, effort, err := BlockModel(cfg, test.model, test.effort)
			require.NoError(t, err)
			assert.Equal(t, test.wantModel, model)
			assert.Equal(t, test.wantEffort, effort)
		})
	}
}
