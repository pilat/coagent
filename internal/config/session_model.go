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

// InheritReasoningLevel keeps an effort chosen elsewhere when the model accepts it, else applies the model's default.
func InheritReasoningLevel(models []ModelEntry, modelID, inherited string) (string, error) {
	if level, err := ResolveReasoningLevel(models, modelID, inherited); err == nil {
		return level, nil
	}

	return ResolveReasoningLevel(models, modelID, "")
}

// BlockModel settles what an AI block starts on: its model, or the default when it names none or one that is no
// longer configured, with its effort where that model accepts it.
func BlockModel(cfg *Config, model, effort string) (string, string, error) {
	running := RunningModel(cfg, model)
	if cfg.UnifiedConfig == nil || len(cfg.UnifiedConfig.Models) == 0 {
		return running, effort, nil
	}

	level, err := InheritReasoningLevel(cfg.UnifiedConfig.Models, running, effort)

	return running, level, err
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
