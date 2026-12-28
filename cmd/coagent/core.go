package main

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/daemon"
	"github.com/pilat/coagent/internal/egress"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/managercontrol"
	"github.com/pilat/coagent/internal/managerdiscovery"
	"github.com/pilat/coagent/internal/marketplace"
	"github.com/pilat/coagent/internal/mcpstore"
	"github.com/pilat/coagent/internal/memory"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/progressruntime"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionbus"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/websearch"
)

func startCore(
	ctx context.Context,
	a *app,
	cfg *config.Config,
	secrets config.Secrets,
	ops configops.Service,
) (*core, error) {
	var marketplaceEntries []config.MarketplaceEntry
	if cfg.UnifiedConfig != nil {
		marketplaceEntries = cfg.UnifiedConfig.Marketplaces
	}

	marketplaces := marketplace.New(git.NewMarketplace(), marketplaceEntries)

	db, err := migrate.Open(ctx)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	a.onStop("db", func(context.Context) error { return db.Close() })

	proxy := egress.New()

	a.onStop("egress", func(context.Context) error { return proxy.Close() })

	components, daemonSvc := newCoreComponents(ctx, cfg, secrets, ops, db, marketplaces, proxy)

	noticeSearchUnconfigured(ctx, cfg)
	a.onStop("daemon", func(ctx context.Context) error { daemonSvc.Shutdown(ctx, 30*time.Second); return nil })

	if err := startBoxSocket(ctx, coagenthome.AgentSocketFileName, daemonSvc.ServeAgents); err != nil {
		return nil, err
	}

	if err := startBoxSocket(ctx, coagenthome.EgressSocketFileName, proxy.Serve); err != nil {
		return nil, err
	}

	if err := daemonSvc.Start(ctx); err != nil {
		return nil, fmt.Errorf("start daemon: %w", err)
	}

	return components, nil
}

func newCoreComponents(
	ctx context.Context,
	cfg *config.Config,
	secrets config.Secrets,
	ops configops.Service,
	db *sql.DB,
	marketplaces *marketplace.Service,
	proxy *egress.Proxy,
) (*core, *daemon.Service) {
	sessionStore := sessionstore.NewStore(db)
	scheduleStore := schedule.NewStore(db, sessionStore)
	curatedStore := memory.NewCuratedStore(db)
	linkStore := subagent.NewStore(db, sessionStore)
	applier := configapply.New(ops, cfg.SecretValues, config.SecretValues(secrets, nil))

	budgetSvc := budget.New(budget.PolicyStore(sessionStore))
	mcpRegistry := mcpstore.NewStore(db)

	scheduleSvc := schedule.NewService(scheduleStore)

	environments := environment.New(cfg.UnifiedConfig)

	bus := sessionbus.New()
	progressSvc := progressruntime.New(sessionStore)
	daemonSvc := daemon.New(
		ctx,
		sessionStore,
		environments,
		proxy,
		linkStore,
		budgetSvc,
		backgroundprocess.NewStore(db, sessionStore),
		progressSvc,
		bus,
		scheduleSvc,
		cfg,
		mcpRegistry,
		applier,
		newWebSearch(cfg),
		curatedStore,
		agentserver.NewSources(marketplaces, mcpRegistry, secrets),
	)

	return newCoreControl(daemonSvc, sessionStore, environments, cfg, bus, scheduleStore, applier), daemonSvc
}

func newCoreControl(
	service *daemon.Service,
	sessions *sessionstore.Store,
	environments environment.Service,
	cfg *config.Config,
	bus *sessionbus.Bus,
	schedules schedule.Store,
	applier *configapply.Service,
) *core {
	discovery := managerdiscovery.New(sessions, environments, cfg)
	controller := managercontrol.New(service, sessions, environments, discovery, bus)

	return &core{
		controller:     controller,
		scheduleStore:  schedules,
		scheduleSender: service,
		sessionStore:   sessions,
		applier:        applier,
	}
}

func newWebSearch(cfg *config.Config) agentserver.WebSearch {
	section := config.SearchToolConfig{}
	if cfg.UnifiedConfig != nil {
		section = cfg.UnifiedConfig.Tools.Search
	}

	return websearch.New(section, websearch.NewClient())
}
