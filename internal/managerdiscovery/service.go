package managerdiscovery

import (
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionstore"
)

// Service provides manager-scoped project and configuration discovery.
type Service struct {
	backend      *sessionstore.Store
	environments environment.Service
	cfg          *config.Config
}

// New keeps manager discovery independent of a tree's file-reading agent.
func New(
	backend *sessionstore.Store,
	environments environment.Service,
	cfg *config.Config,
) *Service {
	return &Service{
		backend:      backend,
		environments: environments,
		cfg:          cfg,
	}
}

func (s *Service) unifiedConfig() *config.UnifiedConfig {
	if s.cfg == nil {
		return nil
	}

	return s.cfg.UnifiedConfig
}
