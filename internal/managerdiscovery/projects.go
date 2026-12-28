package managerdiscovery

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/projectpath"
)

func (s *Service) ListRecentProjects(ctx context.Context) (*controllerapi.ProjectListResultData, error) {
	unified := s.unifiedConfig()

	recent, err := listRecentProjects(
		ctx, s.backend, s.environments, projectRoots{
			projects:  projectpath.ResolveRoot(unified),
			temporary: projectpath.ResolveTemporaryRoot(unified),
		},
	)
	if err != nil {
		return nil, fmt.Errorf("list recent projects: %w", err)
	}

	for i := range recent {
		recent[i].Pipeline = s.pipeline()
	}

	return &controllerapi.ProjectListResultData{Projects: recent}, nil
}

// IsTemporary reports whether workDir is a temporary project's directory; false on a nil Service.
func (s *Service) IsTemporary(workDir string) bool {
	if s == nil {
		return false
	}

	return projectpath.IsTemporaryPath(projectpath.ResolveTemporaryRoot(s.unifiedConfig()), workDir)
}
