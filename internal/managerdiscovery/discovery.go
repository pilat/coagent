package managerdiscovery

import (
	"context"

	"github.com/pilat/coagent/internal/controllerapi"
)

func (s *Service) ListModels(context.Context) (*controllerapi.ConfigModelsResultData, error) {
	var models []controllerapi.ConfigModelInfo

	if unified := s.unifiedConfig(); unified != nil {
		for _, model := range unified.Models {
			info := controllerapi.ConfigModelInfo{
				ID: model.ID, Name: model.Name, DisplayName: model.DisplayName,
				EffortLevels: model.EffortLevels, DefaultEffort: model.DefaultEffort,
				CatalogStale: model.CatalogStale, ContextWindow: model.ContextWindow,
			}
			if model.Pricing != nil {
				info.InputPrice = model.Pricing.InputPrice
				info.OutputPrice = model.Pricing.OutputPrice
			}

			models = append(models, info)
		}
	}

	defaultID := ""
	if len(models) > 0 {
		defaultID = models[0].ID
	}

	return &controllerapi.ConfigModelsResultData{Models: models, DefaultID: defaultID}, nil
}

// SpawnFavorites returns configured paths in order, or a non-nil empty slice.
func (s *Service) SpawnFavorites(context.Context) ([]string, error) {
	var favorites []string
	if unified := s.unifiedConfig(); unified != nil {
		favorites = unified.SpawnFavorites
	}

	if favorites == nil {
		favorites = []string{}
	}

	return favorites, nil
}
