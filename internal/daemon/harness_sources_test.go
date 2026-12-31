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
	loopStore      func(*sessionstore.Store) agentserver.Store
	dbPath         string
	respond        func(string, []llmwire.Message) *llmwire.Response
	clientFor      func(*config.Config) (llm.Client, error)
	configure      func(*config.Config)
	links          func(subagent.Store) subagent.Store
	observeRequest func(providerRequest)
	applier        func(*config.Config) *configapply.Service
	runCommand     commandProgram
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

func (harnessMarketplaceGit) GlobalIdentity(context.Context) (git.Identity, error) {
	return git.Identity{}, nil
}

func newHarnessSources(
	cfg *config.Config,
	registry agentserver.MCPServers,
) *agentserver.Sources {
	return agentserver.NewSources(harnessMarketplaces(cfg), registry, harnessExpandReferences)
}

func harnessExpandReferences(values map[string]string, text string) (string, error) {
	return config.Secrets(values).Expand(text)
}

func harnessMarketplaces(cfg *config.Config) *marketplace.Service {
	var entries []config.MarketplaceEntry
	if cfg.UnifiedConfig != nil {
		entries = cfg.UnifiedConfig.Marketplaces
	}

	return marketplace.New(harnessMarketplaceGit{}, entries)
}

func scriptedAgentBuildInput() sessionbuild.BuildInput {
	return sessionbuild.BuildInput{
		Resources: builtin.NewResources(),
	}
}
