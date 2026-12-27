package sessionbuild

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/config"
)

func TestModelLineUsesCatalogLabelsAndAcceptedEfforts(t *testing.T) {
	tests := []struct {
		name     string
		entry    config.ModelEntry
		model    string
		effort   string
		identity string
	}{
		{
			name: "name without display name",
			entry: config.ModelEntry{
				ID:   "model",
				Name: "Catalog Name",
			},
			model:    "model",
			identity: "Catalog Name (model)",
		},
		{
			name:     "neither name nor display name",
			entry:    config.ModelEntry{ID: "model"},
			model:    "model",
			identity: "model (model)",
		},
		{
			name: "no offered effort levels",
			entry: config.ModelEntry{
				ID:          "model",
				Name:        "Catalog Name",
				DisplayName: "Display Name",
				Reasoning: &config.ReasoningSpec{
					Supported: true,
					Efforts:   []string{"high"},
				},
			},
			model:    "model",
			effort:   "high",
			identity: "Display Name (model)",
		},
		{
			name: "effort outside provider accepted levels",
			entry: config.ModelEntry{
				ID:           "model",
				DisplayName:  "Display Name",
				EffortLevels: []string{"medium", "high"},
				Reasoning: &config.ReasoningSpec{
					Supported: true,
					Efforts:   []string{"low", "high"},
				},
			},
			model:    "model",
			effort:   "medium",
			identity: "Display Name (model), effort low",
		},
		{
			name: "unconfigured model",
			entry: config.ModelEntry{
				ID:           "model",
				DisplayName:  "Display Name",
				EffortLevels: []string{"high"},
			},
			model:    "unconfigured",
			effort:   "high",
			identity: "unconfigured",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := &config.Config{
				UnifiedConfig: &config.UnifiedConfig{Models: []config.ModelEntry{tt.entry}},
			}
			facts := ModelFacts(testCatalog(cfg.UnifiedConfig), "build", tt.model, tt.effort)
			want := "\nYou are running on " + tt.identity +
				". Trust this over anything said earlier in the conversation about which model you are."
			assert.Equal(t, want, facts.PromptSection)
		})
	}
}
