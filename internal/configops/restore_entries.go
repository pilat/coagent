package configops

import (
	"fmt"
	"slices"

	"gopkg.in/yaml.v3"
)

// RestoreProvider makes a provider again what it is in another document, with every field and comment.
func RestoreProvider(doc, from []byte, name string) ([]byte, error) {
	source := topSection(from, providersSection)

	key, wanted := mappingEntry(source, name)
	if wanted == nil {
		return nil, fmt.Errorf("the server does not use a provider %q", name)
	}

	return editSection(doc, providersSection, name, func(providers *yaml.Node) error {
		for i := 0; i+1 < len(providers.Content); i += 2 {
			if providers.Content[i].Value == name {
				providers.Content[i], providers.Content[i+1] = key, wanted

				return nil
			}
		}

		place := restoredProviderPlace(providers, source, key)
		providers.Content = slices.Insert(providers.Content, place, key, wanted)

		return nil
	})
}

// RestoreModel makes a model again what it is in another document. One that is gone returns to its place, but never
// before the first model, which is the default and a choice of its own.
func RestoreModel(doc, from []byte, id string) ([]byte, error) {
	source := topSection(from, modelsSection)

	at := modelIndex(source, id)
	if at < 0 {
		return nil, fmt.Errorf("the server does not use a model %q", id)
	}

	return editModels(doc, id, func(models *yaml.Node) error {
		if i := modelIndex(models, id); i >= 0 {
			models.Content[i] = source.Content[at]

			return nil
		}

		place := restoredPlace(models, source, at)
		models.Content = slices.Insert(models.Content, place, source.Content[at])

		return nil
	})
}

func restoredPlace(models, source *yaml.Node, at int) int {
	place := min(1, len(models.Content))
	for i, model := range source.Content {
		_, id := mappingEntry(model, "id")

		current := modelIndex(models, id.Value)
		if i > at && current > 0 {
			return current
		}

		if i < at && current >= 0 {
			place = max(place, current+1)
		}
	}

	return place
}

func restoredProviderPlace(providers, source, wanted *yaml.Node) int {
	at := slices.Index(source.Content, wanted)
	place := 0

	for i := 0; i < len(source.Content); i += 2 {
		key, _ := mappingEntry(providers, source.Content[i].Value)

		current := slices.Index(providers.Content, key)
		if i > at && current >= 0 {
			return current
		}

		if i < at && current >= 0 {
			place = max(place, current+2)
		}
	}

	return place
}
