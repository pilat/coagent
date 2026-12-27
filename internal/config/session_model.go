package config

import (
	"fmt"
	"slices"
	"strings"
)

// ResolveReasoningLevel validates effort against the model catalog and applies its default.
func ResolveReasoningLevel(models []ModelEntry, modelID, requested string) (string, error) {
	for _, m := range models {
		if m.ID == modelID {
			return resolveEffort(m, requested)
		}
	}

	return "", fmt.Errorf("unknown model: %s", modelID)
}

// RunningModel names the model a session recorded on id runs on: an id no longer
// configured runs on the default model, while the record keeps it.
func RunningModel(cfg *Config, id string) string {
	if id == "" || cfg.UnifiedConfig == nil || !ModelConfigured(cfg.UnifiedConfig.Models, id) {
		return cfg.DefaultModel()
	}

	return id
}

// ModelConfigured accepts an override when an absent catalog provides no evidence to reject it.
func ModelConfigured(models []ModelEntry, model string) bool {
	if model == "" || len(models) == 0 {
		return true
	}

	return slices.ContainsFunc(models, func(m ModelEntry) bool { return m.ID == model })
}

// Models offering no effort choice must not receive an unsupported level.
func resolveEffort(m ModelEntry, requested string) (string, error) {
	if len(m.EffortLevels) == 0 {
		return "", nil
	}

	if requested == "" {
		return m.DefaultEffort, nil
	}

	if !slices.Contains(m.EffortLevels, requested) {
		return "", fmt.Errorf(
			"model %s does not accept reasoning level %q (accepts: %s)",
			m.ID, requested, strings.Join(m.EffortLevels, ", "),
		)
	}

	return requested, nil
}
