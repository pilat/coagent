package daemon

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/runstore"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type stoppedBoxes struct {
	environment.Service
	refs []environment.BoxRef
	seen func()
	err  error
}

func (e *stoppedBoxes) StopBox(_ context.Context, ref environment.BoxRef) error {
	e.refs = append(e.refs, ref)
	if e.seen != nil {
		e.seen()
	}
	return e.err
}

func stopBoxes(h *harness) *stoppedBoxes {
	boxes := &stoppedBoxes{Service: h.mgr.environments}
	h.setEnvironments(boxes)
	return boxes
}

func TestScenario_StopBoxStopsTheRunThatWorksInIt(t *testing.T) {
	respond, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: respond})
	id := h.startRun(onlyAsk("ask"), nil)
	waitForScenarioSignal(t, entered, "the working block")
	session := h.execution(id, "Ask").SessionID
	entry := h.treeAgent(session)
	require.NotNil(t, entry)
	boxes := stopBoxes(h)
	boxes.seen = func() {
		select {
		case <-entry.gone:
		default:
			t.Error("the container was stopped before its agent had left")
		}
	}

	require.NoError(t, h.mgr.StopBox(h.ctx, h.projectID, ""))
	assert.Equal(t, []environment.BoxRef{{ProjectID: h.projectID, WorkDir: h.workDir()}}, boxes.refs)
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
	assert.Equal(t, controllerapi.BlockStopped, h.execution(id, "Ask").State)
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(session).Status)
	assert.Nil(t, h.treeAgent(session))
	assert.Empty(t, lossErrorRows(h, session))

	next := h.restart(func(string, []llmwire.Message) *llmwire.Response {
		t.Error("a stopped box has no work left to resume")
		return textReply("again")
	})
	next.startInboxWake()
	require.NoError(t, next.mgr.Start(next.ctx))
	assert.Equal(t, controllerapi.RunStopped, next.runDetails(id).Run.State)
	assert.Nil(t, next.treeAgent(session))
}

func TestScenario_StopBoxEndsACommandBlockAndSparesTheOtherBox(t *testing.T) {
	probe := newCommandJoinProbe(t)
	h := newHarness(t, harnessOptions{respond: trivialRespond, runCommand: probe.run})
	t.Cleanup(func() { closeOnce(probe.release) })
	other := h.ask("stay in the default box", "done")
	waitBoxTreeIdle(h, other)
	neighbour := h.treeAgent(other)
	require.NotNil(t, neighbour)
	definition := commandOnlyDefinition()
	definition.Image = "node:22-bookworm"
	id := h.startRun(definition, nil)
	waitForScenarioSignal(t, probe.started, "the command")
	boxes := stopBoxes(h)
	boxes.seen = func() {
		select {
		case <-probe.gone:
		default:
			t.Error("the container was stopped before its command had left")
		}
	}

	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- h.mgr.StopBox(ctx, h.projectID, definition.Image) }()
	waitForScenarioSignal(t, probe.ending, "the command is ending")
	cancel()
	select {
	case err := <-stopped:
		t.Fatalf("StopBox returned while the command was still leaving: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	closeOnce(probe.release)
	require.NoError(t, receiveRetirementValue(t, stopped))
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
	require.Len(t, boxes.refs, 1)
	assert.Equal(t, definition.Image, boxes.refs[0].Image)
	assert.Same(t, neighbour, h.treeAgent(other), "another box of the project keeps its agent")
}

func TestHarnessScenario_StopBoxStopsTheGroupAtItsWorkingItem(t *testing.T) {
	held := newHeldCommand()
	h := newHarness(t, harnessOptions{
		respond: trivialRespond,
		runCommand: func(ctx context.Context, command environment.Command, stdout, stderr io.Writer) (int, error) {
			item := command.Environment["COAGENT_ITEM"]
			if item == "two" {
				return held.run(ctx, command, stdout, stderr)
			}
			assert.Equal(t, "one", item)
			_, _ = io.WriteString(stdout, "checked "+item)
			return 0, nil
		},
	})
	definition := scenarioGroup(bashBlock("Check", "make lint"))
	definition.Blocks[0].Group.ForEach.GoOn = true
	id := h.startRun(definition, map[string]string{"todo": "one\ntwo\nthree"})
	waitForScenarioSignal(t, held.started, "the second item's command")
	boxes := stopBoxes(h)

	require.NoError(t, h.mgr.StopBox(h.ctx, h.projectID, ""))
	assert.Len(t, boxes.refs, 1)
	details := h.runDetails(id)
	assert.Equal(t, controllerapi.RunStopped, details.Run.State)
	require.Len(t, details.Executions, 3)
	group, first, second := details.Executions[0], details.Executions[1], details.Executions[2]
	assert.Equal(t, controllerapi.BlockStopped, group.State)
	assert.Equal(t, controllerapi.BlockDone, first.State)
	assert.Equal(t, 2, second.Item)
	assert.Equal(t, group.ID, second.GroupID)
	assert.Equal(t, controllerapi.BlockStopped, second.State)
	running, err := h.mgr.runs.RunningExecutions(h.ctx)
	require.NoError(t, err)
	assert.Empty(t, running)
	text, err := h.mgr.pipelines.HandedOn(h.ctx, group.ID)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"item":"one","state":"done","block":"Check","output":"checked one"},
		{"item":"two","state":"stopped","block":"Check","output":"","errors":"stopped with the run"}]`, text)
}

func TestScenario_StopBoxEndsSessionsAndSendsIdleAgentsAway(t *testing.T) {
	for _, activity := range []string{"working run", "background process", "open read", "idle"} {
		t.Run(activity, func(t *testing.T) {
			working, release := make(chan struct{}), make(chan struct{})
			h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
				if hasUserContaining(messages, "KEEP_WORKING") {
					closeOnce(working)
					<-release
				}
				return textReply("done")
			}})
			t.Cleanup(func() { closeOnce(release) })
			root := h.ask("warm the box", "done")
			waitBoxTreeIdle(h, root)
			entry := h.treeAgent(root)
			require.NotNil(t, entry)
			if activity != "idle" {
				keepBoxAtWork(h, root, entry, activity, working)
			}
			boxes := stopBoxes(h)

			require.NoError(t, h.mgr.StopBox(h.ctx, h.projectID, ""))
			assert.Len(t, boxes.refs, 1)
			waitForScenarioSignal(t, entry.gone, "the agent has left")
			assert.Nil(t, h.treeAgent(root))
			assert.Empty(t, lossErrorRows(h, root))
			want := sessionwire.SessionStatusCompleted
			if activity == "working run" || activity == "background process" {
				want = sessionwire.SessionStatusStopped
			}
			assert.Equal(t, want, h.session(root).Status)
			processes, err := h.mgr.processStore.ListRunningByRoot(h.ctx, root)
			require.NoError(t, err)
			assert.Empty(t, processes)

			closeOnce(release)
			h.reply(root, "use the box again", "done")
			assert.NotNil(t, h.treeAgent(root), "the next message starts it again")
		})
	}
}

func TestScenario_StopBoxStopsTheChatThatHearsOfItsRun(t *testing.T) {
	respond, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: respond})
	h.savePipeline(onlyAsk("ask"))
	chat := h.openProjectChat()
	id := h.chatRun(chat, "Test", nil)
	waitForScenarioSignal(t, entered, "the working block")
	stopBoxes(h)

	require.NoError(t, h.mgr.StopBox(h.ctx, h.projectID, ""))
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
	assert.Equal(t, 1, h.signals(chat))
	assert.Nil(t, h.treeAgent(chat), "the chat's answer does not start the box again")
	assert.False(t, h.mgr.HasActiveLoop(chat))
}

func TestScenario_StopBoxReportsWorkThatEnteredMeanwhile(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	boxes := stopBoxes(h)
	boxes.err = environment.ErrBoxInUse

	require.ErrorIs(t, h.mgr.StopBox(h.ctx, h.projectID, ""), errBoxEntered)
}

func TestScenario_StopBoxAListedRunFinishesBeforeItsStop(t *testing.T) {
	cases := []struct {
		name      string
		block     controllerapi.BlockState
		run       controllerapi.RunState
		readFails bool
	}{
		{name: "succeeded", block: controllerapi.BlockDone, run: controllerapi.RunSucceeded},
		{name: "failed", block: controllerapi.BlockFailed, run: controllerapi.RunFailed},
		{name: "read fails", block: controllerapi.BlockDone, run: controllerapi.RunSucceeded, readFails: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			progress := committedCommand(t, h)
			runs := h.mgr.runs
			boxes := stopBoxes(h)
			release, stopped := holdBoxRunStop(h)

			_, err := runs.EndBlock(h.ctx, progress.Commands[0].ExecutionID, pipeline.Output{State: tc.block})
			require.NoError(t, err)
			assert.Equal(t, tc.run, h.runDetails(progress.RunID).Run.State)
			if tc.readFails {
				// The stop can decode an unnamed pipeline, but the run listing cannot scan a null name.
				_, err := h.db.ExecContext(
					h.ctx,
					`UPDATE runs SET definition = json_remove(definition, '$.name') WHERE id = ?`,
					progress.RunID,
				)
				require.NoError(t, err)
			}

			release()
			err = receiveRetirementValue(t, stopped)
			if tc.readFails {
				assert.Empty(t, boxes.refs)
				require.ErrorContains(t, err, "scan run")
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.run, h.runDetails(progress.RunID).Run.State)
			assert.Equal(t, []environment.BoxRef{{ProjectID: h.projectID, WorkDir: h.workDir()}}, boxes.refs)
		})
	}
}

func holdBoxRunStop(h *harness) (func(), <-chan error) {
	t := h.t
	t.Helper()
	// Only the stop uses this pool, so waiting for its sole connection proves the list has returned.
	db, err := migrate.OpenDB(h.ctx, h.opts.dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(h.ctx)
	require.NoError(t, err)
	release := sync.OnceFunc(func() { assert.NoError(t, conn.Close()) })
	t.Cleanup(release)
	h.mgr.runs = runstore.NewStore(db, sessionstore.NewStore(db), nil)

	before := db.Stats().WaitCount
	done := make(chan error, 1)
	go func() { done <- h.mgr.StopBox(h.ctx, h.projectID, "") }()
	h.waitUntil(
		"the listed run's stop is waiting for a connection",
		func() bool { return db.Stats().WaitCount > before },
	)

	return release, done
}
