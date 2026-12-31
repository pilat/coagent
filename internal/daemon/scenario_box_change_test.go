package daemon

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/tool"
)

type changedBoxEnvironment struct {
	environment.Service
	changed  func(environment.BoxRef)
	removed  int
	replaced int
	withHome bool
	failure  error
}

func TestScenario_BoxRefusalsHaveOnlyTheirReason(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.ask("warm the box", "done")
	waitBoxTreeIdle(h, root)
	failure := errors.New("the old box is removed, but the new one could not be made: Docker refused the image")
	e := &changedBoxEnvironment{Service: h.mgr.environments, changed: func(environment.BoxRef) {}, failure: failure}
	h.setEnvironments(e)
	for name, call := range map[string]func() error{
		"remove":  func() error { return h.mgr.RemoveBox(h.ctx, h.projectID, "", false) },
		"replace": func() error { return h.mgr.ReplaceBox(h.ctx, h.projectID, "") },
	} {
		t.Run(name, func(t *testing.T) {
			err := call()
			require.EqualError(t, err, failure.Error())
			require.ErrorIs(t, err, failure)
		})
	}
}

func TestScenario_ABoxChangeLeavesTheAgentsOfAnotherBoxAlone(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.ask("stay in the default box", "done")
	waitBoxTreeIdle(h, root)
	entry := h.treeAgent(root)
	require.NotNil(t, entry)
	e := &changedBoxEnvironment{Service: h.mgr.environments, changed: func(environment.BoxRef) {}}
	h.setEnvironments(e)
	require.NoError(t, h.mgr.ReplaceBox(h.ctx, h.projectID, "node:22-bookworm"))
	require.NoError(t, h.mgr.RemoveBox(h.ctx, h.projectID, "node:22-bookworm", false))
	assert.Same(t, entry, h.treeAgent(root), "the agent works in the box for the default image")
}

func TestScenario_ABoxIsNotChangedWhileACommandBlockWorks(t *testing.T) {
	probe := newCommandJoinProbe(t)
	h := newHarness(t, harnessOptions{runCommand: probe.run})
	t.Cleanup(func() { closeOnce(probe.release) })
	definition := commandOnlyDefinition()
	definition.Image = "node:22-bookworm"
	id := h.startRun(definition, nil)
	waitForScenarioSignal(t, probe.started, "command works in its named image")
	e := &commandBusyBoxEnvironment{
		changedBoxEnvironment: &changedBoxEnvironment{
			Service: h.mgr.environments,
			changed: func(environment.BoxRef) {},
		},
		image: definition.Image,
		gone:  probe.gone,
	}
	h.setEnvironments(e)
	require.ErrorIs(t, h.mgr.ReplaceBox(h.ctx, h.projectID, definition.Image), errBoxAtWork)
	require.ErrorIs(t, h.mgr.RemoveBox(h.ctx, h.projectID, definition.Image, false), errBoxAtWork)
	require.NoError(t, h.mgr.ReplaceBox(h.ctx, h.projectID, ""))
	require.NoError(t, h.mgr.RemoveBox(h.ctx, h.projectID, "", false))
	assert.Equal(t, 1, e.replaced)
	assert.Equal(t, 1, e.removed)
	closeOnce(probe.finish)
	closeOnce(probe.release)
	waitForScenarioSignal(t, probe.gone, "command leaves its box")
	h.waitRun(id, controllerapi.RunSucceeded)
	require.NoError(t, h.mgr.ReplaceBox(h.ctx, h.projectID, definition.Image))
	require.NoError(t, h.mgr.RemoveBox(h.ctx, h.projectID, definition.Image, false))
	assert.Equal(t, 2, e.replaced)
	assert.Equal(t, 2, e.removed)
}

func TestScenario_ABoxIsRemovedOnceItsIdleAgentsHaveLeft(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	roots := []int64{h.ask("first tree", "done"), h.ask("second tree", "done")}
	for _, root := range roots {
		waitBoxTreeIdle(h, root)
	}
	previous := []*treeAgent{h.treeAgent(roots[0]), h.treeAgent(roots[1])}
	for _, entry := range previous {
		require.NotNil(t, entry)
	}
	e := &changedBoxEnvironment{Service: h.mgr.environments, changed: func(ref environment.BoxRef) {
		assert.Equal(t, h.projectID, ref.ProjectID)
		assert.Equal(t, h.workDir(), ref.WorkDir)
		assert.Empty(t, ref.Image)
		for _, entry := range previous {
			select {
			case <-entry.gone:
			default:
				t.Error("box removal began while an idle agent was still inside")
			}
		}
	}}
	h.setEnvironments(e)
	require.NoError(t, h.mgr.RemoveBox(h.ctx, h.projectID, "", true))
	assert.Equal(t, 1, e.removed)
	assert.True(t, e.withHome)
	for _, root := range roots {
		assert.Nil(t, h.treeAgent(root))
		assert.Empty(t, lossErrorRows(h, root))
	}
	h.reply(roots[0], "use the next box", "done")
	assert.NotEqual(t, previous[0].token, h.treeAgent(roots[0]).token)
}

func TestScenario_ABoxAtWorkIsNotChanged(t *testing.T) {
	for _, activity := range []string{"working run", "background process", "open read", "unrecovered agent"} {
		t.Run(activity, func(t *testing.T) {
			working := make(chan struct{})
			release := make(chan struct{})
			var once sync.Once
			h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
				if hasUserContaining(messages, "KEEP_WORKING") {
					once.Do(func() { close(working) })
					<-release
				}
				return textReply("done")
			}})
			releaseWork := sync.OnceFunc(func() { close(release) })
			t.Cleanup(releaseWork)
			root := h.ask("warm the box", "done")
			waitBoxTreeIdle(h, root)
			entry := h.treeAgent(root)
			require.NotNil(t, entry)
			e := &changedBoxEnvironment{Service: h.mgr.environments, changed: func(environment.BoxRef) {
				t.Error("a box at work reached its destructive act")
			}}
			h.setEnvironments(e)
			keepBoxAtWork(h, root, entry, activity, working)
			require.ErrorIs(t, h.mgr.RemoveBox(h.ctx, h.projectID, "", true), errBoxAtWork)
			require.ErrorIs(t, h.mgr.ReplaceBox(h.ctx, h.projectID, ""), errBoxAtWork)
			assert.Zero(t, e.removed)
			assert.Zero(t, e.replaced)
			if activity == "unrecovered agent" {
				require.ErrorIs(t, h.mgr.RemoveBox(h.ctx, h.projectID, "node:22", false), errBoxAtWork)
				require.ErrorIs(t, h.mgr.ReplaceBox(h.ctx, h.projectID, "node:22"), errBoxAtWork)
			}
			if activity != "unrecovered agent" {
				assert.Same(t, entry, h.treeAgent(root))
			}
			assert.Empty(t, lossErrorRows(h, root))
			releaseWork()
			if activity == "working run" {
				h.waitAnswer(root, "done")
			}
		})
	}
}

func TestScenario_ASleepingRunWakesInANewBox(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: sleepThenAnswer("woke safely")})
	root := h.send("sleep until the box is renewed", nil)
	h.waitUntil("the run has a durable sleep and no working loop", func() bool {
		sleeps, err := h.mgr.schedules.PendingSleeps(h.ctx, root)
		return err == nil && len(sleeps) == 1 && !h.mgr.HasActiveLoop(root)
	})
	waitBoxTreeIdle(h, root)
	previous := h.treeAgent(root)
	require.NotNil(t, previous)
	e := &changedBoxEnvironment{Service: h.mgr.environments, changed: func(ref environment.BoxRef) {
		assert.Equal(t, h.projectID, ref.ProjectID)
		assert.Equal(t, h.workDir(), ref.WorkDir)
		assert.Empty(t, ref.Image)
		select {
		case <-previous.gone:
		default:
			t.Error("box replacement began before the sleeping run's agent left")
		}
	}}
	h.setEnvironments(e)
	require.NoError(t, h.mgr.ReplaceBox(h.ctx, h.projectID, ""))
	assert.Equal(t, 1, e.replaced)
	wakeNeighbour(t, h, root)
	h.waitAnswer(root, "woke safely")
	next := h.treeAgent(root)
	require.NotNil(t, next)
	assert.NotEqual(t, previous.token, next.token)
	messages := h.messages(root)
	assert.Equal(t, 1, countAssistantToolCallsFor(messages, tool.IDSleep))
	assert.Equal(t, 1, countToolResultsFor(messages, tool.IDSleep))
	require.NoError(t, llmtest.ValidateToolPairing(messages))
	assert.Equal(t, 1, h.countOutbox(root, func(text string) bool { return text == "woke safely" }))
	assert.Empty(t, lossErrorRows(h, root))
}

func (e *changedBoxEnvironment) RemoveBox(_ context.Context, ref environment.BoxRef, withHome bool) error {
	e.changed(ref)
	e.removed++
	e.withHome = withHome
	return e.failure
}

func (e *changedBoxEnvironment) ReplaceBox(_ context.Context, ref environment.BoxRef) error {
	e.changed(ref)
	e.replaced++
	return e.failure
}

// A runner leaves the active set before its final tree-locked delivery ends.
func waitBoxTreeIdle(h *harness, root int64) {
	h.t.Helper()
	h.waitUntil("the run's final tree work has ended", func() bool {
		unlock, free := h.mgr.trees.tryLock(root)
		if !free {
			return false
		}
		defer unlock()

		return !h.mgr.HasActiveLoop(root)
	})
}

func keepBoxAtWork(h *harness, root int64, entry *treeAgent, activity string, working <-chan struct{}) {
	h.t.Helper()
	switch activity {
	case "working run":
		h.say(root, "KEEP_WORKING")
		waitForScenarioSignal(h.t, working, "working run reaches the model")
	case "background process":
		startScenarioProcess(h.t, h, root, root, "sleep 300")
	case "open read":
		h.t.Cleanup(h.mgr.agents.reading(entry))
	case "unrecovered agent":
		h.mgr.agents.mu.Lock()
		h.mgr.agents.retire(root)
		h.mgr.agents.mu.Unlock()
		waitForScenarioSignal(h.t, entry.gone, "lost agent leaves no live entry")
		h.mgr.unrecovered.Store(root, true)
		h.t.Cleanup(func() { h.mgr.unrecovered.Delete(root) })
	}
}
