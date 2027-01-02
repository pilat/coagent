package main

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/boxssh"
	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/daemon"
	"github.com/pilat/coagent/internal/egress"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/managercontrol"
	"github.com/pilat/coagent/internal/managerdiscovery"
	"github.com/pilat/coagent/internal/marketplace"
	"github.com/pilat/coagent/internal/mcpstore"
	"github.com/pilat/coagent/internal/memory"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/pipelinestore"
	"github.com/pilat/coagent/internal/progressruntime"
	"github.com/pilat/coagent/internal/runstore"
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

	gitClient := git.NewMarketplace()
	marketplaces := marketplace.New(gitClient, marketplaceEntries)

	identity, err := gitClient.GlobalIdentity(ctx)
	if err != nil {
		logger.Ctx(ctx).Named("main.egress").Warn("read_git_identity", zap.Error(err))
	}

	db, err := migrate.Open(ctx)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	a.onStop("db", func(context.Context) error { return db.Close() })

	proxy, environments, sshNames, err := newBoxNetwork(ctx, a, cfg, secrets, egress.Identity(identity))
	if err != nil {
		return nil, err
	}

	components, daemonSvc := newCoreComponents(ctx, cfg, secrets, ops, db, marketplaces, proxy, environments, sshNames)

	noticeSearchUnconfigured(ctx, cfg)
	a.onStop("daemon", func(ctx context.Context) error { daemonSvc.Shutdown(ctx, 30*time.Second); return nil })

	if err := startBoxSockets(ctx, daemonSvc, proxy); err != nil {
		return nil, err
	}

	if err := daemonSvc.Start(ctx); err != nil {
		return nil, fmt.Errorf("start daemon: %w", err)
	}

	return components, nil
}

func startBoxSockets(ctx context.Context, service *daemon.Service, proxy *egress.Proxy) error {
	if err := startBoxSocket(ctx, coagenthome.AgentSocketFileName, service.ServeAgents); err != nil {
		return err
	}

	return startBoxSocket(ctx, coagenthome.EgressSocketFileName, proxy.Serve)
}

func newCoreComponents(
	ctx context.Context,
	cfg *config.Config,
	secrets config.Secrets,
	ops configops.Service,
	db *sql.DB,
	marketplaces *marketplace.Service,
	proxy *egress.Proxy,
	environments environment.Service,
	sshNames []boxssh.Name,
) (*core, *daemon.Service) {
	sessionStore := sessionstore.NewStore(db)
	scheduleStore := schedule.NewStore(db, sessionStore)
	curatedStore := memory.NewCuratedStore(db)
	linkStore := subagent.NewStore(db, sessionStore)
	settle := func(model, effort string) (string, string, error) { return config.BlockModel(cfg, model, effort) }
	pipelines := pipelinestore.NewStore(db, sessionStore, settle, time.Now)
	runs := runstore.NewStore(db, sessionStore, settle)
	applier := configapply.New(ops, cfg.SecretValues, config.SecretValues(secrets, nil))

	budgetSvc := budget.New(budget.PolicyStore(sessionStore))
	mcpRegistry := mcpstore.NewStore(db)

	scheduleSvc := schedule.NewService(scheduleStore)

	bus := sessionbus.New()
	progressSvc := progressruntime.New(sessionStore)
	daemonSvc := daemon.New(
		ctx,
		sessionStore,
		environments,
		proxy,
		linkStore,
		pipelines,
		runs,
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
		agentserver.NewSources(marketplaces, mcpRegistry, expandReferences),
	)

	return newCoreControl(
		daemonSvc, sessionStore, pipelines, environments, cfg, bus, scheduleStore, applier, sshNames,
	), daemonSvc
}

func newCoreControl(
	service *daemon.Service,
	sessions *sessionstore.Store,
	pipelines *pipelinestore.Store,
	environments environment.Service,
	cfg *config.Config,
	bus *sessionbus.Bus,
	schedules schedule.Store,
	applier *configapply.Service,
	sshNames []boxssh.Name,
) *core {
	discovery := managerdiscovery.New(sessions, environments, cfg)

	names := make([]controllerapi.SSHNameInfo, 0, len(sshNames))
	for _, name := range sshNames {
		names = append(names, controllerapi.SSHNameInfo(name))
	}

	controller := managercontrol.New(
		service, sessions, pipelines, pipelines, environments, discovery, bus, applier, names)

	return &core{
		controller:     controller,
		scheduleStore:  schedules,
		scheduleSender: service,
		startDueRuns:   service.StartDueRuns,
		sessionStore:   sessions,
		applier:        applier,
	}
}

func newBoxNetwork(
	ctx context.Context,
	a *app,
	cfg *config.Config,
	secrets config.Secrets,
	identity egress.Identity,
) (*egress.Proxy, environment.Service, []boxssh.Name, error) {
	var names []string
	if cfg.UnifiedConfig != nil {
		names = cfg.UnifiedConfig.Box.SSH
	}

	sshServer, err := boxssh.New(ctx, names)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("create the ssh server of boxes: %w", err)
	}

	a.onStop("boxssh", sshServer.Close)

	proxy, err := newEgress(cfg, secrets, identity, sshServer)
	if err != nil {
		return nil, nil, nil, err
	}

	a.onStop("egress", func(context.Context) error { return proxy.Close() })

	boxFiles := proxy.BoxFiles()
	maps.Copy(boxFiles, sshServer.BoxFiles())

	return proxy, environment.New(cfg.UnifiedConfig, boxFiles), sshServer.Names(), nil
}

func newEgress(
	cfg *config.Config,
	secrets config.Secrets,
	identity egress.Identity,
	sshServer *boxssh.Server,
) (*egress.Proxy, error) {
	var listed []egress.Secret

	if cfg.UnifiedConfig != nil {
		boxSecrets, err := cfg.UnifiedConfig.BoxSecrets(secrets)
		if err != nil {
			return nil, fmt.Errorf("resolve the secrets of boxes: %w", err)
		}

		for _, secret := range boxSecrets {
			listed = append(listed, egress.Secret(secret))
		}
	}

	proxy, err := egress.New(listed, identity, sshServer)
	if err != nil {
		return nil, fmt.Errorf("create the egress proxy: %w", err)
	}

	return proxy, nil
}

func expandReferences(values map[string]string, text string) (string, error) {
	expanded, err := config.Secrets(values).Expand(text)
	if err != nil {
		return "", fmt.Errorf("expand references: %w", err)
	}

	return expanded, nil
}

func newWebSearch(cfg *config.Config) agentserver.WebSearch {
	section := config.SearchToolConfig{}
	if cfg.UnifiedConfig != nil {
		section = cfg.UnifiedConfig.Tools.Search
	}

	return websearch.New(section, websearch.NewClient())
}
