package daemon

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type mountedFolderAgent struct {
	environment.Agent
	folder string
	before os.FileInfo
}

func (a *mountedFolderAgent) Stale() bool {
	current, err := os.Stat(a.folder)

	return err != nil || !os.SameFile(a.before, current)
}

func TestScenario_AReplacedFolderRefreshesTreesWithoutAgents(t *testing.T) {
	for _, kind := range []string{"new", "retired"} {
		for _, busy := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/busy=%t", kind, busy), func(t *testing.T) {
				checkProjectStartWithoutAgent(t, kind, busy)
			})
		}
	}
}

func TestScenario_AReplacedFolderWaitsForALeavingNeighbour(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.ask("warm the target", "done")
	neighbour, program := warmHeldNeighbour(t, h)
	replaceScenarioFolder(t, h)
	retireScenarioAgent(t, h, neighbour)
	started := observeScenarioLaunch(h, nil)
	ctx, cancel := context.WithTimeout(h.ctx, 2*time.Second)
	defer cancel()
	sent := make(chan error, 1)
	go func() { sent <- h.mgr.sendToSession(ctx, root, "run after the neighbour leaves") }()
	select {
	case <-started:
		t.Error("new agent started before the leaving neighbour exited")
	case <-time.After(100 * time.Millisecond):
	}
	program.Kill()
	select {
	case err := <-sent:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("input did not finish after the neighbour left")
	}
	h.waitAnswer(root, "done")
	requireBarrierSignal(t, started, "replacement did not start after the neighbour left")
	assert.Empty(t, lossErrorRows(h, root))
}

func TestNeighbours_LeavingAliasesExcludeTheOwnPredecessor(t *testing.T) {
	current := &treeAgent{projectID: 7}
	previous := &treeAgent{projectID: 7}
	active := &treeAgent{projectID: 7}
	leaving := &treeAgent{projectID: 7}
	a := &treeAgents{
		byRoot: map[int64]*treeAgent{1: current, 2: active, 9: {projectID: 9}},
		leaving: map[int64]*treeAgent{
			1: previous, 3: previous, 4: leaving, 5: leaving, 6: active,
		},
	}
	neighbours := a.neighbours(&sessionwire.SessionRecord{ID: 1, ProjectID: 7})
	assert.Len(t, neighbours, 2, "one active neighbour and one distinct leaving neighbour")
	var entries []*treeAgent
	for _, neighbour := range neighbours {
		entries = append(entries, neighbour.entry)
		if neighbour.entry == active {
			assert.Equal(t, int64(2), neighbour.rootID)
		}
	}
	assert.ElementsMatch(t, []*treeAgent{active, leaving}, entries)
}

func checkProjectStartWithoutAgent(t *testing.T, kind string, busy bool) {
	t.Helper()
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	var root int64
	if kind == "retired" {
		root = h.ask("warm the target", "done")
		entry := retireScenarioAgent(t, h, root)
		requireBarrierSignal(t, entry.gone, "the target's idle agent did not leave")
	}
	neighbour := h.ask("keep an idle neighbour warm", "done")
	entry := h.treeAgent(neighbour)
	if busy {
		defer holdStaleActivity(t, h, neighbour, entry, "process")()
	}
	replaceScenarioFolder(t, h)
	var mustLeave *treeAgent
	if !busy {
		mustLeave = entry
	}
	started := observeScenarioLaunch(h, mustLeave)
	if root == 0 {
		root = h.send("activate in the replaced folder", nil)
	} else {
		h.say(root, "activate in the replaced folder")
	}
	h.waitAnswer(root, "done")
	requireBarrierSignal(t, started, "the target's agent did not start")
	if busy {
		assert.Same(t, entry, h.treeAgent(neighbour))
	}
	assert.True(t, hasUserContaining(h.messages(root), "activate in the replaced folder"))
	assert.Empty(t, lossErrorRows(h, root))
}

func replaceScenarioFolder(t *testing.T, h *harness) {
	t.Helper()
	folder := h.workDir()
	before, err := os.Stat(folder)
	require.NoError(t, err)
	h.mgr.agents.mu.Lock()
	for _, entry := range h.mgr.agents.byRoot {
		entry.process = &mountedFolderAgent{Agent: entry.process, folder: folder, before: before}
	}
	h.mgr.agents.mu.Unlock()
	require.NoError(t, os.Rename(folder, folder+".old"))
	require.NoError(t, os.Mkdir(folder, 0o700))
}

func retireScenarioAgent(t *testing.T, h *harness, root int64) *treeAgent {
	t.Helper()
	unlock, err := h.mgr.trees.lock(h.ctx, root)
	require.NoError(t, err)
	defer unlock()
	h.mgr.agents.mu.Lock()
	entry := h.mgr.agents.retire(root)
	h.mgr.agents.mu.Unlock()
	require.NotNil(t, entry)
	return entry
}

func warmHeldNeighbour(t *testing.T, h *harness) (int64, *shutdownDeadlineAgent) {
	t.Helper()
	e := &shutdownDeadlineEnvironment{
		Service:  h.mgr.agents.environments,
		programs: make(chan *shutdownDeadlineAgent, 1),
	}
	h.mgr.agents.environments = e
	root := h.ask("warm the held neighbour", "done")
	program := <-e.programs
	h.mgr.agents.environments = e.Service
	t.Cleanup(program.Kill)
	return root, program
}

func observeScenarioLaunch(h *harness, mustLeave *treeAgent) <-chan struct{} {
	started := make(chan struct{})
	var once sync.Once
	h.agentConnections.mu.Lock()
	h.agentConnections.observe = func(agent.Server, string) {
		if mustLeave != nil {
			select {
			case <-mustLeave.gone:
			default:
				h.t.Error("idle neighbour was not ended before the new agent started")
			}
		}
		once.Do(func() { close(started) })
	}
	h.agentConnections.mu.Unlock()
	return started
}
