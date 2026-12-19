package daemon

import (
	"context"
	"errors"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/llm"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/marketplace"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool/builtin"
)

var _ git.Client = harnessMarketplaceGit{}

type harnessOptions struct {
	memories       bool
	loopStore      func(*sessionstore.Store) agentserver.Store
	dbPath         string
	respond        func(string, []llmwire.Message) *llmwire.Response
	clientFor      func(*config.Config) (llm.Client, error)
	configure      func(*config.Config)
	links          func(subagent.Store) subagent.Store
	observeRequest func(providerRequest)
	applier        func(*config.Config) *configapply.Service
	secrets        config.Secrets
}

type harnessMarketplaceGit struct{}

func (harnessMarketplaceGit) Clone(ctx context.Context, repoURL, destPath string) error {
	return errors.New("marketplace fixture must already be planted")
}

func (harnessMarketplaceGit) Pull(ctx context.Context, repoPath string) error {
	return nil
}

func (harnessMarketplaceGit) IsCloned(ctx context.Context, repoPath string) bool {
	return ctx.Err() == nil
}

func (harnessMarketplaceGit) GetRemoteURL(ctx context.Context, repoPath string) (string, error) {
	return "", nil
}

func (harnessMarketplaceGit) HealthCheck(ctx context.Context, repoPath string) error {
	return nil
}

func (harnessMarketplaceGit) RepositoryState(ctx context.Context, workDir string) (git.RepositoryState, error) {
	return git.RepositoryState{Status: git.RepositoryNotRepository}, nil
}

func (harnessMarketplaceGit) Branch(ctx context.Context, workDir string) (string, error) {
	return "", git.ErrNotARepo
}

func newHarnessSources(
	cfg *config.Config,
	registry agentserver.MCPServers,
	secrets config.Secrets,
) *agentserver.Sources {
	return agentserver.NewSources(harnessMarketplaces(cfg), registry, secrets)
}

func harnessMarketplaces(cfg *config.Config) *marketplace.Service {
	var entries []config.MarketplaceEntry
	if cfg.UnifiedConfig != nil {
		entries = cfg.UnifiedConfig.Marketplaces
	}

	return marketplace.New(harnessMarketplaceGit{}, entries)
}

func scriptedAgentBuildInput(cfg *config.Config) sessionbuild.BuildInput {
	return sessionbuild.BuildInput{
		Config:    cfg,
		Resources: builtin.NewResources(),
	}
}
