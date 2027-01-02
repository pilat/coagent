package telegram

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/daemon"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/llm"
	"github.com/pilat/coagent/internal/localapi"
	"github.com/pilat/coagent/internal/managercontrol"
	"github.com/pilat/coagent/internal/managerdiscovery"
	"github.com/pilat/coagent/internal/marketplace"
	"github.com/pilat/coagent/internal/mcpstore"
	"github.com/pilat/coagent/internal/memory"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/pipelinestore"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/progressruntime"
	"github.com/pilat/coagent/internal/runstore"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionbus"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool/builtin"
	"github.com/pilat/coagent/internal/websearch"
)

type telegramHarnessEgress struct{}

func newDelayedTelegramHarness(t *testing.T) *delayedTelegramHarness {
	return newDelayedTelegramHarnessWithClient(t, func(*config.Config) (llm.Client, error) {
		return delayedTelegramClient{}, nil
	})
}

func newDelayedTelegramHarnessWithClient(
	t *testing.T,
	clientFactory func(*config.Config) (llm.Client, error),
) *delayedTelegramHarness {
	t.Helper()
	return newDelayedTelegramHarnessWithReads(t, clientFactory, nil, nil)
}

func newDelayedTelegramHarnessWithReads(
	t *testing.T,
	clientFactory func(*config.Config) (llm.Client, error),
	decorateServer func(server agent.Server) agent.Server,
	decorateEnvironment func(service environment.Service) environment.Service,
) *delayedTelegramHarness {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.Mkdir(filepath.Join(home, coagenthome.DirName), 0o700))

	dbPath := filepath.Join(home, "coagent.db")
	db, err := migrate.OpenDB(t.Context(), dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(t.Context())
	require.NoError(t, err)

	sessions := sessionstore.NewStore(db)
	workDir := filepath.Join(home, "project")
	require.NoError(t, os.Mkdir(workDir, 0o700))
	cfg := &config.Config{Model: "fake-model", WorkDir: workDir}
	client, clientErr := clientFactory(cfg)
	var build sessionbuild.BuildInput
	if clientErr != nil {
		cfg.UnifiedConfig = &config.UnifiedConfig{Models: []config.ModelEntry{{ID: "fake-model", Provider: "missing"}}}
		build = sessionbuild.BuildInput{Resources: builtin.NewResources()}
	} else {
		build = scriptedBuildInput(
			t,
			cfg,
			func(*config.Config) (llm.Client, error) { return client, nil },
		)
	}
	outputRoot, err := coagenthome.Join(coagenthome.ProcessesDirName)
	require.NoError(t, err)
	bus := sessionbus.New()
	progress := progressruntime.New(sessions)
	socket := telegramAgentSocket(t)
	var environments environment.Service = &telegramEnvironment{
		Service: environment.New(cfg.UnifiedConfig, nil),
		program: func(ctx context.Context, token string) error {
			transport, closeTransport := agentclient.NewTransport(socket)
			defer closeTransport()
			agentBuild := build
			agentBuild.Supervisor = processsupervisor.New(outputRoot)
			agentBuild.GitClient = git.New()
			var server agent.Server = agentclient.New(telegramAgentTransport{Transport: transport, connection: ctx}, token)
			if decorateServer != nil {
				server = decorateServer(server)
			}
			return agent.New(server, agentBuild).Run(ctx)
		},
	}
	if decorateEnvironment != nil {
		environments = decorateEnvironment(environments)
	}
	registry := mcpstore.NewStore(db)
	marketplaces := marketplace.New(nil, nil)
	settle := func(model, effort string) (string, string, error) {
		return config.BlockModel(cfg, model, effort)
	}
	pipelines := pipelinestore.NewStore(db, sessions, settle, time.Now)
	service := daemon.New(
		context.Background(),
		sessions,
		environments,
		telegramHarnessEgress{},
		subagent.NewStore(db, sessions),
		pipelines,
		runstore.NewStore(db, sessions, settle),
		budget.New(sessions),
		backgroundprocess.NewStore(db, sessions),
		progress,
		bus,
		schedule.NewService(schedule.NewStore(db, sessions)),
		cfg,
		registry,
		configapply.New(
			configops.New(filepath.Join(home, "config.yaml"), filepath.Join(home, "secrets.yaml")),
			cfg.SecretValues,
			nil,
		),
		websearch.New(config.SearchToolConfig{}, websearch.NewClient()),
		memory.NewCuratedStore(db),
		agentserver.NewSources(marketplaces, registry, func(values map[string]string, text string) (string, error) {
			return config.Secrets(values).Expand(text)
		}),
	)

	serveTelegramAgents(t, service, socket)
	t.Cleanup(func() { service.Shutdown(context.Background(), 3*time.Second) })
	controllers := managercontrol.New(
		service,
		sessions,
		pipelines,
		pipelines,
		environments,
		managerdiscovery.New(sessions, environments, cfg),
		bus,
		nil,
		nil,
	)
	transport, err := localapi.NewInProcess(t.Context(), controllers).Transport(delayedTelegramManagerID)
	require.NoError(t, err)

	return &delayedTelegramHarness{
		db:         db,
		controller: controllers.ForManager(delayedTelegramManagerID), controllers: controllers, sessions: sessions,
		transport: transport, bus: bus,
		service: service, workDir: workDir, recorder: &delayedTelegramRecorder{},
	}
}

func (telegramHarnessEgress) NewKeys() map[string]string                   { return nil }
func (telegramHarnessEgress) Open(string, map[string]string, ...zap.Field) {}
func (telegramHarnessEgress) End(string)                                   {}
