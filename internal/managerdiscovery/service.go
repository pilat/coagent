package managerdiscovery

import (
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/marketplace"
	"github.com/pilat/coagent/internal/sessionstore"
)

// Service provides manager-scoped project and configuration discovery.
type Service struct {
	backend      *sessionstore.Store
	environments environment.Service
	cfg          *config.Config
	marketplaces *marketplace.Service
}

func New(
	backend *sessionstore.Store,
	environments environment.Service,
	cfg *config.Config,
	marketplaces *marketplace.Service,
) *Service {
	return &Service{
		backend:      backend,
		environments: environments,
		cfg:          cfg,
		marketplaces: marketplaces,
	}
}

func (s *Service) unifiedConfig() *config.UnifiedConfig {
	if s.cfg == nil {
		return nil
	}

	return s.cfg.UnifiedConfig
}
