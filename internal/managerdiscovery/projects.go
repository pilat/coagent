package managerdiscovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/projectpath"
)

func (s *Service) CreateProject(
	ctx context.Context,
	data controllerapi.ProjectCreateData,
) (*controllerapi.ProjectCreateResultData, error) {
	if data.Temporary && data.Name == "" {
		return s.createGeneratedTemporaryProject(ctx)
	}

	name, err := projectpath.SanitizeName(data.Name)
	if err != nil {
		return nil, fmt.Errorf("sanitize project name: %w", err)
	}

	root := projectpath.ResolveRoot(s.unifiedConfig())
	if data.Temporary {
		root = projectpath.ResolveTemporaryRoot(s.unifiedConfig())
	}

	path := filepath.Join(root, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, fmt.Errorf("create project dir: %w", err)
	}

	return s.registerProject(ctx, name, path)
}

func (s *Service) ListRecentProjects(ctx context.Context) (*controllerapi.ProjectListResultData, error) {
	unified := s.unifiedConfig()

	recent, err := listRecentProjects(
		ctx, s.backend, projectRoots{
			projects: projectpath.ResolveRoot(unified), temporary: projectpath.ResolveTemporaryRoot(unified),
			worktrees: projectpath.ResolveWorktreesRoot(unified),
		},
	)
	if err != nil {
		return nil, fmt.Errorf("list recent projects: %w", err)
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

// createGeneratedTemporaryProject never reopens an existing directory under a generated name.
func (s *Service) createGeneratedTemporaryProject(ctx context.Context) (*controllerapi.ProjectCreateResultData, error) {
	root := projectpath.ResolveTemporaryRoot(s.unifiedConfig())
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create temporary root: %w", err)
	}

	suffix := make([]byte, 2)
	if _, err := rand.Read(suffix); err != nil {
		return nil, fmt.Errorf("generate project name: %w", err)
	}

	name := "tmp-" + time.Now().Format("0102-1504") + "-" + hex.EncodeToString(suffix)

	path := filepath.Join(root, name)
	if err := os.Mkdir(path, 0o755); err != nil {
		return nil, fmt.Errorf("create project dir: %w", err)
	}

	return s.registerProject(ctx, name, path)
}

func (s *Service) registerProject(
	ctx context.Context,
	name, path string,
) (*controllerapi.ProjectCreateResultData, error) {
	projectID, err := s.backend.GetOrCreateProject(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("resolve project: %w", err)
	}

	return &controllerapi.ProjectCreateResultData{ID: projectID, Name: name, Path: path}, nil
}
