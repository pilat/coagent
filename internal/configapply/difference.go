package configapply

import (
	"maps"
	"reflect"
	"slices"

	"github.com/pilat/coagent/internal/config"
)

// Difference kinds and changes compare saved settings with those in use; they never carry values.
const (
	KindBoxImage     = "box_image"
	KindBoxSecret    = "box_secret"
	KindBoxSSHName   = "box_ssh_name"
	KindProvider     = "provider"
	KindModel        = "model"
	KindDefaultModel = "default_model"
	// KindOther stands once for every difference in settings that a client does not edit.
	KindOther = "other"

	Added   = "added"
	Changed = "changed"
	Removed = "removed"
)

// Difference is one setting that two configurations do not share.
type Difference struct {
	Kind string
	// Name tells settings of one kind apart; it is empty where there is only one.
	Name string
	// Change is what turned the first configuration into the second.
	Change string
}

func settingsOf(cfg *config.UnifiedConfig) Settings {
	settings := Settings{
		BoxImage:     cfg.Box.ImageName(),
		BoxSSHNames:  slices.Sorted(maps.Keys(boxSSHNames(cfg))),
		Providers:    providers(cfg),
		Models:       models(cfg),
		DefaultModel: defaultModel(cfg),
	}

	for _, name := range slices.Sorted(maps.Keys(cfg.Box.Secrets)) {
		settings.BoxSecrets = append(
			settings.BoxSecrets,
			BoxSecret{Name: name, Hosts: slices.Clone(cfg.Box.Secrets[name])},
		)
	}

	return settings
}

// differences compares what the files mean, so a comment or another layout is no difference.
func differences(before, after *config.UnifiedConfig) []Difference {
	var found []Difference

	if before.Box.ImageName() != after.Box.ImageName() {
		found = append(found, Difference{Kind: KindBoxImage, Change: Changed})
	}

	found = append(
		found,
		entryDifferences(KindBoxSecret, unordered(before.Box.Secrets), unordered(after.Box.Secrets))...)

	found = append(found, entryDifferences(KindBoxSSHName, boxSSHNames(before), boxSSHNames(after))...)
	found = append(found, entryDifferences(KindProvider, before.Providers, after.Providers)...)
	found = append(found, entryDifferences(KindModel, modelsByID(before), modelsByID(after))...)

	if defaultModel(before) != defaultModel(after) {
		found = append(found, Difference{Kind: KindDefaultModel, Change: Changed})
	}

	if !reflect.DeepEqual(otherSettings(before), otherSettings(after)) {
		found = append(found, Difference{Kind: KindOther, Change: Changed})
	}

	return found
}

func entryDifferences[V any](kind string, before, after map[string]V) []Difference {
	names := maps.Clone(before)
	if names == nil {
		names = make(map[string]V)
	}

	maps.Copy(names, after)

	var found []Difference

	for _, name := range slices.Sorted(maps.Keys(names)) {
		was, existed := before[name]
		is, exists := after[name]

		switch {
		case !existed:
			found = append(found, Difference{Kind: kind, Name: name, Change: Added})
		case !exists:
			found = append(found, Difference{Kind: kind, Name: name, Change: Removed})
		case !reflect.DeepEqual(was, is):
			found = append(found, Difference{Kind: kind, Name: name, Change: Changed})
		}
	}

	return found
}

// unordered makes lists comparable in which the order means nothing.
func unordered(lists map[string][]string) map[string][]string {
	sorted := make(map[string][]string, len(lists))
	for name, list := range lists {
		sorted[name] = slices.Sorted(slices.Values(list))
	}

	return sorted
}

// otherSettings is the configuration without what differences names itself.
func otherSettings(cfg *config.UnifiedConfig) config.UnifiedConfig {
	other := *cfg
	other.Box = config.BoxConfig{}
	other.Providers = nil
	other.Models = nil
	other.RemovedKeys = nil
	other.Revision = ""

	return other
}

// boxSSHNames is a set: neither the order of the names nor a repeated one means anything.
func boxSSHNames(cfg *config.UnifiedConfig) map[string]bool {
	names := make(map[string]bool, len(cfg.Box.SSH))
	for _, name := range cfg.Box.SSH {
		names[name] = true
	}

	return names
}

func modelsByID(cfg *config.UnifiedConfig) map[string]config.ModelEntry {
	byID := make(map[string]config.ModelEntry, len(cfg.Models))
	for _, model := range cfg.Models {
		model.Tags = slices.Sorted(slices.Values(model.Tags))
		byID[model.ID] = model
	}

	return byID
}

func defaultModel(cfg *config.UnifiedConfig) string {
	return (&config.Config{UnifiedConfig: cfg}).DefaultModel()
}
