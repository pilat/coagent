package sessionbuild

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestResolveModelFactsUsesOnlyTheGrantedChoice(t *testing.T) {
	for _, effort := range []string{"", "high"} {
		cfg := &config.Config{Model: "other", UnifiedConfig: &config.UnifiedConfig{
			Models: []config.ModelEntry{{ID: "other"}, {ID: "granted", ContextWindow: 12345}},
		}}
		record := &sessionwire.SessionRecord{ID: 1, Model: "removed", ReasoningLevel: "low"}
		in := BuildInput{Config: cfg, Record: record, ModelID: "granted", Effort: effort}
		facts, err := ResolveModelFacts(t.Context(), in)
		require.NoError(t, err)
		assert.Equal(t, "granted", facts.ID)
		assert.Equal(t, effort, facts.Effort)
		assert.Equal(t, 12345, facts.ContextWindow)
		assert.Equal(t, "other", cfg.Model)
		assert.Equal(t, "removed", record.Model)
		assert.Equal(t, "low", record.ReasoningLevel)
	}
}

func TestResolveModelFactsRequiresAGrantedModel(t *testing.T) {
	in := BuildInput{
		Config: &config.Config{Model: "default", UnifiedConfig: &config.UnifiedConfig{
			Models: []config.ModelEntry{{ID: "default"}},
		}},
		Record: &sessionwire.SessionRecord{ID: 1, Model: "default"},
	}
	_, err := ResolveModelFacts(t.Context(), in)
	require.EqualError(t, err, "model choice is required")
}
