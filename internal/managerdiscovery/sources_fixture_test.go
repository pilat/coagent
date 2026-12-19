package managerdiscovery

import (
	"context"
	"errors"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/marketplace"
)

var _ git.Client = discoveryMarketplaceGit{}

type discoveryMarketplaceGit struct{}

func (discoveryMarketplaceGit) Clone(ctx context.Context, repoURL, destPath string) error {
	return errors.New("marketplace fixture must already be planted")
}

func (discoveryMarketplaceGit) Pull(ctx context.Context, repoPath string) error {
	return nil
}

func (discoveryMarketplaceGit) IsCloned(ctx context.Context, repoPath string) bool {
	return ctx.Err() == nil
}

func (discoveryMarketplaceGit) GetRemoteURL(ctx context.Context, repoPath string) (string, error) {
	return "", nil
}

func (discoveryMarketplaceGit) HealthCheck(ctx context.Context, repoPath string) error {
	return nil
}

func (discoveryMarketplaceGit) RepositoryState(ctx context.Context, workDir string) (git.RepositoryState, error) {
	return git.RepositoryState{Status: git.RepositoryNotRepository}, nil
}

func (discoveryMarketplaceGit) Branch(ctx context.Context, workDir string) (string, error) {
	return "", git.ErrNotARepo
}

func discoveryMarketplaces(cfg *config.Config) *marketplace.Service {
	return marketplace.New(discoveryMarketplaceGit{}, cfg.UnifiedConfig.Marketplaces)
}
