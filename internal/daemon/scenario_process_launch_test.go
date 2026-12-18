package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

type launchOrdering struct {
	name       string
	child      bool
	registered bool
	boundary   string
}

type launchRegistrationAgent struct {
	sessionbuild.Agent
	registered bool
	entered    chan<- sessionwire.Process
	wait       func(context.Context, int64) error
}

func TestScenario_EndingASessionDuringALaunchLeavesNoProcess(t *testing.T) {
	orderings := []launchOrdering{
		{name: "stop before registration", boundary: "stop"},
		{name: "stop after registration", registered: true, boundary: "stop"},
		{name: "stop_subagent before registration", child: true, boundary: "stop_subagent"},
		{name: "kill during subagent launch", child: true, boundary: "kill"},
		{name: "kill after registration", registered: true, boundary: "kill"},
		{name: "clear during root launch", boundary: "clear"},
		{name: "shutdown before registration", boundary: "shutdown"},
	}
	for _, ordering := range orderings {
		t.Run(ordering.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "command.pid")
			command := "echo $$ > '" + marker + "'; sleep 30"
			respond := launchScenarioReplies(command, ordering.registered || ordering.child)
			h := newHarness(t, harnessOptions{respond: respond})
			root := h.createRoot(nil)
			entered := make(chan sessionwire.Process, 1)
			connect := h.mgr.agents.connect
			h.mgr.agents.connect = func(server *agentserver.Server, token string) sessionbuild.Agent {
				return &launchRegistrationAgent{
					Agent:      connect(server, token),
					registered: ordering.registered,
					entered:    entered,
					wait: func(ctx context.Context, owner int64) error {
						return awaitLaunchBoundary(ctx, h, ordering.boundary, root, owner)
					},
				}
			}
			owner := root
			if ordering.child {
				h.startInboxWake()
				child, err := h.mgr.Spawn(h.ctx, subagent.SpawnRequest{
					ParentID:  root,
					AgentType: "general",
					Prompt:    "LAUNCH_WORK child",
					Blocking:  false,
				})
				require.NoError(t, err)
				owner = child.ChildID
			} else {
				h.say(root, "LAUNCH_WORK root")
			}
			var process sessionwire.Process
			select {
			case process = <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("registration was not reached")
			}
			pid := launchedCommandPID(t, h, marker)
			switch ordering.boundary {
			case "stop":
				h.say(root, "/stop")
			case "stop_subagent":
				stopped, err := h.mgr.StopChild(h.ctx, root, owner)
				require.NoError(t, err)
				assert.True(t, stopped.Changed)
				assert.Equal(t, sessionwire.SessionStatusActive, h.session(root).Status)
			case "kill":
				h.say(root, "/kill")
			case "clear":
				h.say(root, "/clear")
			case "shutdown":
				h.shutdown()
			}
			h.waitUntil("launched command is gone", func() bool { return launchedCommandGone(pid) })
			running, err := h.mgr.processStore.ListRunningByRoot(h.ctx, root)
			require.NoError(t, err)
			assert.Empty(t, running)
			assert.Zero(t, h.processInputs(process.ID))
			if ordering.registered || ordering.boundary == "stop_subagent" {
				final := h.waitProcess(process.ID, sessionwire.ProcessStateCancelled)
				intent := sessionwire.ProcessIntentSessionStopped
				if ordering.boundary == "kill" {
					intent = sessionwire.ProcessIntentSessionKilled
				}
				assert.Equal(t, intent, final.HostIntent)
			} else {
				_, err := h.mgr.processStore.GetProcess(h.ctx, process.ID)
				require.ErrorIs(t, err, sessionwire.ErrProcessNotFound)
			}
			if ordering.name == "stop before registration" {
				assert.Equal(t, "Stopped by user.", lastToolResultContent(h.messages(root), "bash"))
			}
			if ordering.boundary == "kill" {
				require.ErrorContains(t, h.mgr.sendToSession(h.ctx, root, "later input"), "is killed")
				return
			}
			if ordering.boundary == "shutdown" {
				h = h.restart(nil)
				require.NoError(t, h.mgr.Start(h.ctx))
				h.waitUntil("interrupted launch settled", func() bool {
					return countToolResultsFor(h.messages(root), "bash") == 1
				})
				assert.Equal(t, interruptedCallNotice, lastToolResultContent(h.messages(root), "bash"))
			}
			replyID := root
			if ordering.boundary == "clear" {
				replyID, err = h.store.ResolveReplacement(h.ctx, root)
				require.NoError(t, err)
				assert.NotEqual(t, root, replyID)
				assert.NotNil(t, h.session(root).KilledAt)
			}
			h.reply(replyID, "later input", "later answer")
		})
	}
}

func (a *launchRegistrationAgent) RegisterProcess(ctx context.Context, owner int64, process sessionwire.Process) error {
	if a.registered {
		if err := a.Agent.RegisterProcess(ctx, owner, process); err != nil {
			return fmt.Errorf("register before launch boundary: %w", err)
		}
	}
	a.entered <- process
	if err := a.wait(ctx, owner); err != nil {
		return err
	}
	if a.registered {
		return nil
	}
	return a.Agent.RegisterProcess(ctx, owner, process)
}

func launchScenarioReplies(command string, background bool) func(string, []llmwire.Message) *llmwire.Response {
	return func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "later input") {
			return textReply("later answer")
		}
		if hasToolResultFor(messages, "bash") || !hasUserContaining(messages, "LAUNCH_WORK") {
			return textReply("launch settled")
		}
		params := `{"command":` + mustQuoteJSON(command) + `,"background":` + strconv.FormatBool(background) + `}`
		return callReply("launch-bash", "bash", params)
	}
}

func awaitLaunchBoundary(ctx context.Context, h *harness, boundary string, root, owner int64) error {
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		reached := h.mgr.life.closed()
		if boundary != "shutdown" {
			target, status := root, sessionwire.SessionStatusStopping
			if boundary == "stop_subagent" {
				target = owner
			}
			if boundary == "kill" || boundary == "clear" {
				status = sessionwire.SessionStatusTerminating
			}
			record, err := h.store.GetSession(ctx, target)
			if err != nil {
				return fmt.Errorf("read launch boundary: %w", err)
			}
			reached = record.Status == status
		}
		if reached {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("registration context was cancelled: %w", err)
			}
			return nil
		}
		select {
		case <-tick.C:
		case <-deadline.C:
			return fmt.Errorf("wait for %s launch boundary: %w", boundary, context.DeadlineExceeded)
		}
	}
}

func launchedCommandPID(t *testing.T, h *harness, path string) int {
	t.Helper()
	var pid int
	h.waitUntil("command wrote its pid", func() bool {
		data, err := os.ReadFile(path)
		if err != nil {
			return false
		}
		pid, err = strconv.Atoi(strings.TrimSpace(string(data)))
		return err == nil && pid > 0
	})
	return pid
}

func launchedCommandGone(pid int) bool {
	if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return true
	}
	stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	return err == nil && strings.Contains(string(stat), ") Z ")
}
