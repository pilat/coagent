package daemon

import (
	"context"
	"io"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

// heldCommand runs until it is cancelled.
type heldCommand struct {
	once    sync.Once
	started chan struct{}
}

func TestHarnessScenario_RunPassesDataFromBashToAIToBash(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "executed")
	hostile := "$(touch " + marker + ") `touch " + marker + "` \"; touch " + marker + " #' \\\n\n$HOME {{input.task}} é"
	var scripts []string
	h := newHarness(t, harnessOptions{
		respond: func(string, []llmwire.Message) *llmwire.Response { return textReply(hostile) },
		runCommand: func(ctx context.Context, command environment.Command, stdout, stderr io.Writer) (int, error) {
			scripts = append(scripts, command.Script)
			return realProgram(ctx, command, stdout, stderr)
		},
	})
	const count = "printf '%s' \"$COAGENT_INPUT_TASK\" | wc -c; echo careful >&2"
	const show = "printf '%s' \"$COAGENT_BLOCK_READ\"; printf '%s' \"$COAGENT_BLOCK_COUNT_STATUS\" >&2"
	id := h.startRun(controllerapi.Pipeline{
		Image:  "commands:one",
		Inputs: []controllerapi.PipelineInput{{Name: "task"}},
		Blocks: []controllerapi.Block{
			bashBlock("Count", count),
			aiBlock("Read", "{{Count}}|{{Count.errors}}"),
			bashBlock("Show", show),
		},
		Connections: []controllerapi.Connection{after("", "Count"), after("Count", "Read"), after("Read", "Show")},
	}, map[string]string{"task": "four"})
	h.waitRun(id, controllerapi.RunSucceeded)

	assert.Equal(t, map[int64]int64{h.execution(id, "Read").SessionID: id}, h.servedRunIDs())
	messages := h.messages(h.execution(id, "Read").SessionID)
	assert.True(t, hasUserContaining(messages, "<block_output block=\"Count\">\n4\n</block_output>|"+
		"<block_output block=\"Count\" part=\"errors\">\ncareful\n</block_output>"))
	shown := h.execution(id, "Show")
	assert.Contains(t, []string{hostile + "0", "0" + hostile}, h.blockOutput(shown.ID),
		"the answer arrives byte for byte; two pipes have no order")
	assert.Equal(t, []string{count, show}, scripts, "no value becomes part of a script")
	assert.NoFileExists(t, marker)
	h.agentConnections.mu.Lock()
	defer h.agentConnections.mu.Unlock()
	require.Len(t, h.agentConnections.trees, 3)
	for _, tree := range h.agentConnections.trees {
		assert.Equal(t, "commands:one", tree.Image)
	}
}

func TestHarnessScenario_StopRunEndsWhatWorksSideBySide(t *testing.T) {
	respond, entered := blockedRespond(t)
	command := newHeldCommand()
	h := newHarness(t, harnessOptions{respond: respond, runCommand: command.run})
	id := h.startRun(sideBySidePipeline(), nil)
	waitForScenarioSignal(t, entered, "model call")
	waitForScenarioSignal(t, command.started, "command")

	require.NoError(t, h.mgr.StopRun(h.ctx, id, ""))
	details := h.runDetails(id)
	assert.Equal(t, controllerapi.RunStopped, details.Run.State)
	assert.Len(t, details.Executions, 2, "nothing more started")
	session := h.execution(id, "Ask").SessionID
	h.waitUntil("session is stopped", func() bool {
		return h.session(session).Status == sessionwire.SessionStatusStopped && !h.mgr.HasActiveLoop(session)
	})
	h.waitUntil("command has ended", func() bool {
		_, runs := h.mgr.commands.Load(h.execution(id, "Watch").ID)
		return !runs
	})
	assert.Equal(t, "half of it\n", h.blockOutput(h.execution(id, "Watch").ID))
	require.NoError(t, h.mgr.StopRun(h.ctx, id, ""), "an interrupted stop can be repeated")
}

func TestHarnessScenario_RestartFailsARunningCommandAndRunAgainFinishes(t *testing.T) {
	command := newHeldCommand()
	first := newHarness(t, harnessOptions{respond: trivialRespond, runCommand: command.run})
	id := first.startRun(controllerapi.Pipeline{
		Blocks:      []controllerapi.Block{bashBlock("Build", "build"), aiBlock("Tell", "{{Build}}")},
		Connections: []controllerapi.Connection{after("", "Build"), after("Build", "Tell")},
	}, nil)
	waitForScenarioSignal(t, command.started, "command")
	first.opts.runCommand = func(_ context.Context, _ environment.Command, stdout, _ io.Writer) (int, error) {
		_, _ = io.WriteString(stdout, "built")
		return 0, nil
	}

	second := first.restart(nil)
	require.NoError(t, second.mgr.Start(second.ctx))
	second.waitRun(id, controllerapi.RunFailed)
	build := second.execution(id, "Build")
	assert.Equal(t, interruptedByRestart, build.Reason)
	assert.Nil(t, build.ExitStatus)
	assert.Equal(t, "half of it\n", second.blockOutput(build.ID))
	assert.Equal(t, 1, build.Attempt, "it is not run again by itself")

	require.NoError(t, second.mgr.RunAgain(second.ctx, id, "Build", 0))
	second.waitRun(id, controllerapi.RunSucceeded)
	assert.True(t, hasUserContaining(second.messages(second.execution(id, "Tell").SessionID), "built"))
}

func TestHarnessScenario_ARunningCommandShowsItsOutput(t *testing.T) {
	command := newHeldCommand()
	h := newHarness(t, harnessOptions{runCommand: command.run})
	id := h.startRun(controllerapi.Pipeline{
		Blocks:      []controllerapi.Block{bashBlock("Build", "build")},
		Connections: []controllerapi.Connection{after("", "Build")},
	}, nil)
	waitForScenarioSignal(t, command.started, "command")
	h.waitUntil("output is saved while it runs", func() bool {
		return h.blockOutput(h.execution(id, "Build").ID) == "half of it\n"
	})
	require.Equal(t, controllerapi.BlockRunning, h.execution(id, "Build").State)
}

func TestHarnessScenario_ACommandNeedsTheReplacedFoldersIdleAgentsGone(t *testing.T) {
	var previous *treeAgent
	h := newHarness(t, harnessOptions{
		respond: trivialRespond,
		runCommand: func(context.Context, environment.Command, io.Writer, io.Writer) (int, error) {
			select {
			case <-previous.gone:
				return 0, nil
			default:
				return 1, nil
			}
		},
	})
	previous = h.treeAgent(h.ask("warm the tree", "done"))
	require.NotNil(t, previous)
	h.waitUntil("the supervisor retains its process", func() bool {
		h.mgr.agents.mu.Lock()
		defer h.mgr.agents.mu.Unlock()
		return previous.process != nil
	})
	h.mgr.agents.mu.Lock()
	previous.process = &staleTestAgent{Agent: previous.process}
	h.mgr.agents.mu.Unlock()

	id := h.startRun(pipelineOf([]controllerapi.Block{bashBlock("Build", "build")}, after("", "Build")), nil)
	h.waitRun(id, controllerapi.RunSucceeded)
}

func newHeldCommand() *heldCommand { return &heldCommand{started: make(chan struct{})} }

func (c *heldCommand) run(ctx context.Context, _ environment.Command, stdout, _ io.Writer) (int, error) {
	_, _ = io.WriteString(stdout, "half of it\n")
	c.once.Do(func() { close(c.started) })
	<-ctx.Done()
	return 0, ctx.Err()
}

func sideBySidePipeline() controllerapi.Pipeline {
	return controllerapi.Pipeline{
		Blocks: []controllerapi.Block{
			aiBlock("Ask", "ask"),
			bashBlock("Watch", "watch"),
			bashBlock("Join", "join"),
		},
		Connections: []controllerapi.Connection{
			after("", "Ask"),
			after("", "Watch"),
			after("Ask", "Join"),
			after("Watch", "Join"),
		},
	}
}
