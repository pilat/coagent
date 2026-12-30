package configapply

import (
	"maps"
	"reflect"
	"slices"

	"github.com/pilat/coagent/internal/config"
)

// Difference kinds and changes compare saved settings with those in use; they never carry values.
const (
	KindBoxImage  = "box_image"
	KindBoxSecret = "box_secret"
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

func settingsOf(cfg *config.UnifiedConfig, mask func(string) string) Settings {
	settings := Settings{BoxImage: mask(cfg.Box.ImageName())}

	for _, name := range slices.Sorted(maps.Keys(cfg.Box.Secrets)) {
		secret := BoxSecret{Name: mask(name)}
		for _, host := range cfg.Box.Secrets[name] {
			secret.Hosts = append(secret.Hosts, mask(host))
		}

		settings.BoxSecrets = append(settings.BoxSecrets, secret)
	}

	return settings
}

// differences compares what the files mean, so a comment or another layout is no difference.
func differences(before, after *config.UnifiedConfig, mask func(string) string) []Difference {
	var found []Difference

	if before.Box.ImageName() != after.Box.ImageName() {
		found = append(found, Difference{Kind: KindBoxImage, Change: Changed})
	}

	found = append(
		found,
		entryDifferences(KindBoxSecret, unordered(before.Box.Secrets), unordered(after.Box.Secrets))...)

	if !reflect.DeepEqual(otherSettings(before), otherSettings(after)) {
		found = append(found, Difference{Kind: KindOther, Change: Changed})
	}

	for i := range found {
		found[i].Name = mask(found[i].Name)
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
	other.RemovedKeys = nil
	other.Revision = ""

	other.Models = slices.Clone(cfg.Models)
	for i := range other.Models {
		other.Models[i].Tags = slices.Sorted(slices.Values(other.Models[i].Tags))
	}

	return other
}
