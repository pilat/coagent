package daemon

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/mcpstore"
	"github.com/pilat/coagent/internal/progressruntime"
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionbus"
	"github.com/pilat/coagent/internal/subagent"
)

var _ schedule.SessionSender = (*Service)(nil)

type lifetime struct {
	mu      sync.Mutex
	ctx     context.Context //nolint:containedctx // Daemon lifetime for joined workers.
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	closing bool
}

// Service owns session runners, admission and recovery for the daemon lifetime.
type Service struct {
	agents       *treeAgents
	environments environment.Service
	store        Store
	links        subagent.Store
	schedules    schedule.Service
	budgets      budget.Service
	processStore backgroundprocess.Store
	processes    backgroundprocess.Service
	supervisor   ProcessSupervisor
	unrecovered  sync.Map
	progress     *progressruntime.Runtime
	applier      *configapply.Service
	mcpStore     mcpstore.Store
	bus          *sessionbus.Bus
	build        sessionbuild.BuildInput
	models       models
	browser      registry.BrowserSettings
	life         *lifetime
	runners      *runnerSet
	trees        *treeLocks
	routes       *routes
	clock        *budgetClock
	parks        parkSet
	liveMu       sync.Mutex
	idleParts    idlePartsCache
}

func New(
	ctx context.Context,
	build sessionbuild.BuildInput,
	store Store,
	environments environment.Service,

	links subagent.Store,
	budgetSvc budget.Service,
	processStore backgroundprocess.Store,
	supervisor ProcessSupervisor,
	progressSvc *progressruntime.Runtime,
	pubsub *sessionbus.Bus,
	scheduleSvc schedule.Service,
	cfg *config.Config,
	mcpStore mcpstore.Store,
	applier *configapply.Service,
	search agentserver.WebSearch,
	connect ConnectAgent,
) *Service {
	s := &Service{
		runners:      newRunnerSet(),
		build:        build,
		store:        store,
		environments: environments,
		processStore: processStore,
		supervisor:   supervisor,
		mcpStore:     mcpStore,
		applier:      applier,

		links:     links,
		budgets:   budgetSvc,
		schedules: scheduleSvc,
		bus:       pubsub,
		progress:  progressSvc,
		trees:     &treeLocks{},
		routes:    &routes{child: make(map[int64]bool)},
		life:      newLifetime(),
		models:    newModels(cfg),
		browser:   sessionbuild.BrowserSettings(cfg.UnifiedConfig),
		clock:     newBudgetClock(),
	}

	s.agents = newTreeAgents(
		store,
		&agentEvents{daemon: s},
		processLedger{Store: processStore, life: s.life},
		s,
		orchestratorHost{s: s},
		scheduleSvc,
		build.MemoryStore,
		mcpStore,
		agentBudgets{daemon: s},
		applier,
		search,
		connect,
	)

	s.processes = backgroundprocess.NewService(processStore)

	return s
}

func (s *Service) Shutdown(ctx context.Context, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	s.life.close()
	s.clock.close()
	runners := s.runners.closeAndSnapshot()
	done := make(chan struct{})

	go func() {
		for _, rs := range runners {
			rs.Cancel()
		}

		if err := s.supervisor.CancelAll(ctx); err != nil {
			logger.Ctx(ctx).Named("daemon.process").Warn("shutdown_cancel_failed", zap.Error(err))
		}

		for _, rs := range runners {
			<-rs.Done()
		}

		s.life.wait()

		if err := sessionbuild.CloseToolResources(s.build.Resources); err != nil {
			logger.Ctx(ctx).Named("manager.shutdown").Warn("close_tool_resources", zap.Error(err))
		}

		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		logger.Ctx(ctx).Named("manager.shutdown").Warn("shutdown_timeout", zap.Int("remaining_sessions", len(runners)))
	}
}

func newLifetime() *lifetime {
	ctx, cancel := context.WithCancel(context.Background())
	return &lifetime{ctx: ctx, cancel: cancel}
}

// Go runs fn on the lifetime context; a panic is logged under component.
func (l *lifetime) Go(component string, fn func(context.Context)) bool {
	if !l.enter() {
		return false
	}
	go func() {
		defer l.leave()
		defer func() {
			if v := recover(); v != nil {
				logger.Ctx(l.ctx).Named(component).Error("worker_panic", zap.Any("panic", v), zap.Stack("stack"))
			}
		}()

		fn(l.ctx)
	}()

	return true
}

// enter registers work Shutdown must wait for; false once Shutdown began.
func (l *lifetime) enter() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closing {
		return false
	}

	l.wg.Add(1)

	return true
}

func (l *lifetime) leave() { l.wg.Done() }

func (l *lifetime) closed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.closing
}

func (l *lifetime) close() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.closing = true
	l.cancel()
}

func (l *lifetime) wait() { l.wg.Wait() }
