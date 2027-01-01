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
	"github.com/pilat/coagent/internal/pipelinestore"
	"github.com/pilat/coagent/internal/progressruntime"
	"github.com/pilat/coagent/internal/runstore"
	"github.com/pilat/coagent/internal/schedule"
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
// Ending locks precede tree fences, which precede live-state locks.
type Service struct {
	agents       *treeAgents
	environments environment.Service
	store        Store
	links        subagent.Store
	pipelines    *pipelinestore.Store
	runs         *runstore.Store
	commands     sync.Map // Execution ids to registered commands, retained until their physical work ends.
	schedules    schedule.Service
	budgets      budget.Service
	processStore backgroundprocess.Store
	processes    backgroundprocess.Service
	unrecovered  sync.Map
	progress     *progressruntime.Runtime
	applier      *configapply.Service
	mcpStore     mcpstore.Store
	memories     agentserver.Memories
	bus          *sessionbus.Bus
	config       *config.Config
	models       models
	life         *lifetime
	runners      *runnerSet
	trees        *treeLocks
	endings      *treeLocks
	routes       *routes
	clock        *budgetClock
	parks        triggerSet
	recoveries   triggerSet
	ending       <-chan struct{}
	liveMu       sync.Mutex
	idleParts    idlePartsCache
}

// New keeps admission and agent ownership under the same daemon lifetime.
func New(
	ctx context.Context,
	store Store,
	environments environment.Service,
	egress Egress,

	links subagent.Store,
	pipelines *pipelinestore.Store,
	runs *runstore.Store,
	budgetSvc budget.Service,
	processStore backgroundprocess.Store,
	progressSvc *progressruntime.Runtime,
	pubsub *sessionbus.Bus,
	scheduleSvc schedule.Service,
	cfg *config.Config,
	mcpStore mcpstore.Store,
	applier *configapply.Service,
	search agentserver.WebSearch,
	memories agentserver.Memories,
	sources *agentserver.Sources,
) *Service {
	s := &Service{
		runners:      newRunnerSet(),
		config:       cfg,
		store:        store,
		environments: environments,
		processStore: processStore,
		mcpStore:     mcpStore,
		memories:     memories,
		applier:      applier,

		links:     links,
		pipelines: pipelines,
		runs:      runs,
		budgets:   budgetSvc,
		schedules: scheduleSvc,
		bus:       pubsub,
		progress:  progressSvc,
		trees:     &treeLocks{},
		endings:   &treeLocks{},
		routes:    &routes{child: make(map[int64]bool)},
		life:      newLifetime(),
		models:    newModels(cfg),
		clock:     newBudgetClock(),
		ending:    ctx.Done(),
	}

	s.agents = newTreeAgents(
		store,
		&agentEvents{daemon: s},
		processLedger{Store: processStore, life: s.life},
		s,
		projectChatHost{s: s},
		scheduleSvc,
		memories,
		mcpStore,
		agentBudgets{daemon: s},
		applier,
		search,
		environments,
		egress,
		sources,
		&s.unrecovered,
		s.agentLost,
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

		for _, rs := range runners {
			<-rs.Done()
		}

		s.life.wait()

		s.agents.close()

		if err := s.agents.server.Close(); err != nil {
			logger.Ctx(ctx).Named("daemon.agent").Warn("close_agent_socket", zap.Error(err))
		}

		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		s.agents.kill()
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

func (l *lifetime) afterClose(fn func()) func() bool {
	return context.AfterFunc(l.ctx, fn)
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
