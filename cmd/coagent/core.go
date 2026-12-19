package main

import (
	"context"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/daemon"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/managercontrol"
	"github.com/pilat/coagent/internal/managerdiscovery"
	"github.com/pilat/coagent/internal/mcpstore"
	"github.com/pilat/coagent/internal/memory"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/progressruntime"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionbus"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool/builtin"
	"github.com/pilat/coagent/internal/websearch"
)

func startCore(
	ctx context.Context,
	a *app,
	cfg *config.Config,
	secrets config.Secrets,
	ops configops.Service,
) (*core, error) {
	gitClient := git.New()

	marketplaceGitClient, err := newMarketplaceGitClient(ctx, cfg)
	if err != nil {
		return nil, err
	}

	cache := loader.NewMarketplaceCache(marketplaceGitClient)

	db, err := migrate.Open(ctx)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	a.onStop("db", func(context.Context) error { return db.Close() })

	sessionStore := sessionstore.NewStore(db)
	scheduleStore := schedule.NewStore(db, sessionStore)
	curatedStore := memory.NewCuratedStore(db)
	linkStore := subagent.NewStore(db, sessionStore)
	applier := configapply.New(ops, cfg.SecretValues, config.SecretValues(secrets, nil))

	budgetSvc := budget.New(budget.PolicyStore(sessionStore))
	mcpRegistry := mcpstore.NewStore(db)

	scheduleSvc := schedule.NewService(scheduleStore)

	buildInput := newAgentBuildInput(ctx, cfg, secrets, curatedStore, gitClient, mcpRegistry, cache)
	environments := environment.New(cfg.UnifiedConfig, agentProgram(buildInput))

	bus := sessionbus.New()
	progressSvc := progressruntime.New(sessionStore)
	daemonSvc := daemon.New(
		ctx,
		sessionStore,
		environments,
		linkStore,
		budgetSvc,
		backgroundprocess.NewStore(db, sessionStore),
		buildInput.Supervisor,
		progressSvc,
		bus,
		scheduleSvc,
		cfg,
		mcpRegistry,
		applier,
		newWebSearch(cfg),
		curatedStore,
		gitClient,
	)

	discovery := managerdiscovery.New(sessionStore, environments, cfg, cache)
	controller := managercontrol.New(daemonSvc, sessionStore, environments, discovery, bus, cache)

	noticeSearchUnconfigured(ctx, cfg)

	if err := daemonSvc.Start(ctx); err != nil {
		return nil, fmt.Errorf("start daemon: %w", err)
	}

	a.onStop("daemon", func(ctx context.Context) error { daemonSvc.Shutdown(ctx, 30*time.Second); return nil })

	return &core{
		controller:     controller,
		scheduleStore:  scheduleStore,
		scheduleSender: daemonSvc,
		sessionStore:   sessionStore,
		applier:        applier,
	}, nil
}

func newAgentBuildInput(
	ctx context.Context,
	cfg *config.Config,
	secrets config.Secrets,
	memories memory.CuratedStore,
	gitClient git.Client,
	mcpServers mcpstore.Store,
	cache *loader.MarketplaceCache,
) sessionbuild.BuildInput {
	return sessionbuild.BuildInput{
		Supervisor:         newProcessSupervisor(ctx),
		Config:             cfg,
		Secrets:            secrets,
		MemoryStore:        memories,
		GitClient:          gitClient,
		MCPStore:           mcpServers,
		MarketplaceCache:   cache,
		SubagentCandidates: config.SubagentCandidates(cfg.UnifiedConfig),
	}
}

func newWebSearch(cfg *config.Config) agentserver.WebSearch {
	section := config.SearchToolConfig{}
	if cfg.UnifiedConfig != nil {
		section = cfg.UnifiedConfig.Tools.Search
	}

	return websearch.New(section, builtin.NewRestrictedClient())
}
