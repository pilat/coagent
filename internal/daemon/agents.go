package daemon

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

const agentLossLimit = 3

var _ agentserver.Subagents = (*Service)(nil)

// Egress opens the network to an agent's box for as long as its tree token is valid.
type Egress interface {
	NewKeys() map[string]string
	Open(token string, virtualKeys map[string]string, holder ...zap.Field)
	End(token string)
}

type treeAgents struct {
	server       *agentserver.Server
	egress       Egress
	environments environment.Service
	mu           sync.Mutex // Lock before agentserver mutexes; no database or filesystem calls while held.
	byRoot       map[int64]*treeAgent
	leaving      map[int64]*treeAgent
	losses       map[int64]int
	unrecovered  *sync.Map
	lost         func(rootID int64, gone <-chan struct{})
}

type treeAgent struct {
	projectID int64
	image     string // Of its box; empty for the default image.
	token     string
	process   environment.Agent
	vacated   chan struct{}
	gone      chan struct{}
	ran       bool
	reads     int
	lastUse   time.Time
}

func newTreeAgents(
	store agentserver.Store,
	events agentserver.Events,
	processes agentserver.Processes,
	subagents agentserver.Subagents,
	project agentserver.ProjectTools,
	schedules agentserver.Schedules,
	memories agentserver.Memories,
	mcpServers agentserver.MCPServers,
	budgets agentserver.Budgets,
	configuration agentserver.Configuration,
	search agentserver.WebSearch,
	environments environment.Service,
	egress Egress,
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
			project,
			schedules,
			memories,
			mcpServers,
			budgets,
			configuration,
			search,
			sources,
		),
		environments: environments,
		egress:       egress,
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

	tree.VirtualKeys = a.egress.NewKeys()

	token, err := a.server.Open(rootID, tree)
	if err != nil {
		return nil, fmt.Errorf("open tree control: %w", err)
	}

	entry := &treeAgent{
		projectID: tree.ProjectID,
		image:     tree.Image,
		token:     token,
		vacated:   make(chan struct{}),
		gone:      make(chan struct{}),
		lastUse:   time.Now(),
	}

	a.egress.Open(token, tree.VirtualKeys, zap.Int64("project_id", tree.ProjectID), zap.Int64("root_id", rootID))

	a.byRoot[rootID] = entry
	go a.run(rootID, entry, a.leaving[rootID], tree)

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

	a.egress.End(entry.token)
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

func (a *treeAgents) kill() {
	a.mu.Lock()
	defer a.mu.Unlock()

	for _, entry := range a.byRoot {
		if entry.process != nil {
			entry.process.Kill()
		}
	}

	for _, entry := range a.leaving {
		if entry.process != nil {
			entry.process.Kill()
		}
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
