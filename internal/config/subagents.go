package config

// SubagentCandidates lists configured models explicitly tagged for subagent selection.
func SubagentCandidates(cfg *UnifiedConfig) []ModelEntry {
	if cfg == nil {
		return nil
	}

	var candidates []ModelEntry

	for _, entry := range cfg.Models {
		if len(entry.Tags) != 0 {
			candidates = append(candidates, entry)
		}
	}

	return candidates
}
