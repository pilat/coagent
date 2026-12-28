package daemon

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"

	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/localapi"
	"github.com/pilat/coagent/internal/marketplace"
	"github.com/pilat/coagent/internal/sessionwire"
)

type heldReadMarketplaceGit struct {
	harnessMarketplaceGit
	started chan struct{}
	release chan struct{}
	pulls   atomic.Int32
}

type observedReadMarketplaces struct {
	service *marketplace.Service
	calls   atomic.Int32
	waiting chan struct{}
	once    sync.Once
}

type observedReadContext struct {
	context.Context
	onWait func()
}

// Pull isolates refresh cancellation without starting a Git process.
func (g *heldReadMarketplaceGit) Pull(ctx context.Context, path string) error {
	if g.pulls.Add(1) != 1 {
		return nil
	}
	close(g.started)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-g.release:
		return nil
	}
}

// Sources makes enrollment in the URL wait observable to the scenario.
func (s *observedReadMarketplaces) Sources(ctx context.Context) ([]sessionwire.SourceFile, []sessionwire.SourceFile) {
	if s.calls.Add(1) == 2 {
		ctx = observeReadWait(ctx, func() { s.once.Do(func() { close(s.waiting) }) })
	}
	return s.service.Sources(ctx)
}

// Done exposes the cancellation wait without introducing a scheduling delay.
func (c observedReadContext) Done() <-chan struct{} {
	c.onWait()
	return c.Context.Done()
}

func observeReadWait(ctx context.Context, onWait func()) context.Context {
	return observedReadContext{
		Context: ctx,
		onWait:  onWait,
	}
}

func holdOperatorMarketplace(t *testing.T, h *harness) (*heldReadMarketplaceGit, <-chan struct{}) {
	t.Helper()
	plugin := filepath.Join(
		os.Getenv("HOME"),
		".coagent",
		"cache",
		"marketplaces",
		"fixture-owner",
		"fixture-repo",
		"plugins",
		"guide",
	)
	writeSourcesFile(t, filepath.Join(plugin, ".claude-plugin", "plugin.json"), `{"name":"guide","version":"1.0.0"}`)
	writeSourcesFile(t, filepath.Join(plugin, "skills", "market-guide", "SKILL.md"),
		skillDoc("market-guide", "Marketplace guide", "Read a file."))
	git := &heldReadMarketplaceGit{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	t.Cleanup(func() { closeOnce(git.release) })
	service := marketplace.New(git, []config.MarketplaceEntry{{
		URL:     "github.com/fixture-owner/fixture-repo",
		Plugins: []string{"guide"},
	}})
	sources := &observedReadMarketplaces{
		service: service,
		waiting: make(chan struct{}),
	}
	s := h.mgr
	require.NoError(t, s.agents.server.Close())
	s.agents.server = agentserver.New(
		h.store,
		&agentEvents{daemon: s},
		processLedger{
			Store: s.processStore,
			life:  s.life,
		},
		s,
		orchestratorHost{s: s},
		s.schedules,
		s.memories,
		s.mcpStore,
		agentBudgets{daemon: s},
		s.applier,
		newHarnessSearch(s.config),
		agentserver.NewSources(sources, s.mcpStore, harnessExpandReferences),
	)
	h.serveAgentSocket()
	return git, sources.waiting
}

func operatorReadDiscovery(t *testing.T, h *harness) coagentv1connect.DiscoveryServiceClient {
	t.Helper()
	transport, err := localapi.NewInProcess(t.Context(), newTestController(h.mgr)).Transport("alpha")
	require.NoError(t, err)
	return coagentv1connect.NewDiscoveryServiceClient(connect.NewClient(transport))
}

func requestReadSkills(ctx context.Context, client coagentv1connect.DiscoveryServiceClient, root int64) error {
	_, err := client.ListSkills(ctx, &coagentv1.ListSkillsRequest{SessionId: root})
	return err
}
