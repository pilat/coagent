package daemon

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionwire"
)

const agentLossLimit = 3

var _ agentserver.Subagents = (*Service)(nil)

type treeAgents struct {
	server       *agentserver.Server
	environments environment.Service
	mu           sync.Mutex // Lock before agentserver mutexes; no database calls while held.
	byRoot       map[int64]*treeAgent
	leaving      map[int64]*treeAgent
	losses       map[int64]int
	unrecovered  *sync.Map
	lost         func(rootID int64, gone <-chan struct{})
}

type treeAgent struct {
	token   string
	vacated chan struct{}
	gone    chan struct{}
	ran     bool
	reads   int
	lastUse time.Time
}

func newTreeAgents(
	store agentserver.Store,
	events agentserver.Events,
	processes agentserver.Processes,
	subagents agentserver.Subagents,
	host orchestrator.Host,
	schedules agentserver.Schedules,
	memories agentserver.Memories,
	mcpServers agentserver.MCPServers,
	budgets agentserver.Budgets,
	configuration agentserver.Configuration,
	search agentserver.WebSearch,
	environments environment.Service,
	sources *agentserver.Sources,
	unrecovered *sync.Map,
	lost func(rootID int64, gone <-chan struct{}),
) *treeAgents {
	return &treeAgents{
		server: agentserver.New(
			store,
			events,
			processes,
			subagents,
			host,
			schedules,
			memories,
			mcpServers,
			budgets,
			configuration,
			search,
			sources,
		),
		environments: environments,
		byRoot:       make(map[int64]*treeAgent),
		leaving:      make(map[int64]*treeAgent),
		losses:       make(map[int64]int),
		unrecovered:  unrecovered,
		lost:         lost,
	}
}

func (a *treeAgents) start(rootID int64, tree sessionwire.Tree) (*treeAgent, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if entry := a.byRoot[rootID]; entry != nil {
		entry.use()
		return entry, nil
	}

	token, err := a.server.Open(rootID, tree)
	if err != nil {
		return nil, fmt.Errorf("open tree control: %w", err)
	}

	entry := &treeAgent{
		token:   token,
		vacated: make(chan struct{}),
		gone:    make(chan struct{}),
		lastUse: time.Now(),
	}

	a.byRoot[rootID] = entry
	go a.run(rootID, entry, a.leaving[rootID])

	return entry, nil
}

func (a *treeAgents) running(rootID int64) *treeAgent {
	a.mu.Lock()
	defer a.mu.Unlock()

	entry := a.byRoot[rootID]
	if entry != nil {
		entry.use()
	}

	return entry
}

func (a *treeAgents) run(rootID int64, entry, previous *treeAgent) {
	var err error

	defer func() {
		if value := recover(); value != nil {
			logger.Named("daemon.agent").Error("agent_panic", zap.Any("panic", value), zap.Stack("stack"))
			err = fmt.Errorf("supervise session agent: panic: %v", value)
		}

		a.leave(rootID, entry, err)
	}()

	if previous != nil {
		<-previous.vacated
	}

	a.mu.Lock()
	launch := a.byRoot[rootID] == entry
	a.mu.Unlock()

	if !launch {
		return
	}

	program := a.environments.StartAgent(a.server.Transport(), entry.token)

	err = a.supervise(entry.token, program)
	if err == nil {
		err = program.Err()
	}
}

func (a *treeAgents) supervise(token string, program environment.Agent) error {
	overdue := a.server.Launched(token)
	select {
	case <-program.Done():
		// A completed program must not turn a stop deadline into an unexpected loss.
		select {
		case cause := <-overdue:
			return cause
		default:
			return nil
		}
	case cause := <-overdue:
		program.Kill()
		<-program.Done()

		return cause
	}
}

func (a *treeAgents) leave(rootID int64, entry *treeAgent, cause error) {
	a.mu.Lock()
	present := a.byRoot[rootID] == entry
	attached := a.server.Attached(entry.token)

	lost := present && attached
	if lost {
		// A replacement must see the recovery gate before the dead entry disappears.
		a.unrecovered.Store(rootID, true)

		if !errors.Is(cause, agentserver.ErrStopOverdue) {
			a.losses[rootID]++
		}
	}

	if present {
		delete(a.byRoot, rootID)
	}
	a.mu.Unlock()

	if lost {
		a.lost(rootID, entry.gone)
	}

	endErr := agentserver.ErrAgentEnded

	if present && !attached {
		if cause == nil {
			cause = agentserver.ErrAgentEnded
		}

		endErr = agentserver.NewStartError(cause)
	}

	a.server.End(entry.token, endErr)
	a.mu.Lock()
	entry.vacate()
	close(entry.gone)

	for root, leaving := range a.leaving {
		if leaving == entry {
			delete(a.leaving, root)
		}
	}
	a.mu.Unlock()
}

// Callers hold mu so the idle decision cannot be overtaken by a read.
func (a *treeAgents) retire(rootID int64) *treeAgent {
	entry := a.byRoot[rootID]
	if entry == nil {
		return a.leaving[rootID]
	}

	delete(a.byRoot, rootID)
	a.leaving[rootID] = entry
	a.server.Shutdown(entry.token)

	return entry
}

func (a *treeAgents) close() {
	a.mu.Lock()
	for root := range a.byRoot {
		a.retire(root)
	}

	entries := make([]*treeAgent, 0, len(a.leaving))
	for _, entry := range a.leaving {
		entries = append(entries, entry)
	}
	a.mu.Unlock()

	for _, entry := range entries {
		<-entry.gone
	}
}

func (a *treeAgents) succeed(rootID, nextID int64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	entry := a.byRoot[rootID]
	if entry == nil {
		entry = a.leaving[rootID]
	}

	if entry != nil {
		a.leaving[nextID] = entry
	}
}

func (a *treeAgents) release(rootID int64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	entry := a.byRoot[rootID]
	if entry == nil {
		entry = a.leaving[rootID]
	}

	if entry == nil {
		return
	}

	entry.vacate()

	for root, predecessor := range a.leaving {
		if root != rootID && predecessor == entry {
			delete(a.leaving, root)
		}
	}
}

func (e *treeAgent) vacate() {
	select {
	case <-e.vacated:
	default:
		close(e.vacated)
	}
}
