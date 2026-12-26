package daemon

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

const afterWaitAnswer = "the cut turn went on"

type afterWaitFixture struct {
	*harness
	root    int64
	path    string
	reached chan struct{}
	release chan struct{}
}

func newAfterWaitFixture(t *testing.T, wait, moment string) *afterWaitFixture {
	t.Helper()
	f := &afterWaitFixture{
		path:    filepath.Join(t.TempDir(), "executions"),
		reached: make(chan struct{}, 16),
		release: make(chan struct{}),
	}
	f.harness = newHarness(t, harnessOptions{respond: f.responder(wait, moment)})
	t.Cleanup(func() { closeOnce(f.release) })
	f.root = f.send("wait, then go on", nil)
	if wait != "task" {
		waitForOwnedSleep(t, f.harness, f.root)
		if wait == "compact" {
			f.say(f.root, "/compact")
		} else {
			fireOwnedSleep(t, f.harness, f.root)
		}
	}
	if moment == "bash" {
		f.waitUntil("the command wrote its line", func() bool {
			data, err := os.ReadFile(f.path)
			return err == nil && string(data) == "once\n"
		})
	} else {
		waitForScenarioSignal(t, f.reached, "the turn reached the cut")
	}
	return f
}

func (f *afterWaitFixture) responder(wait, moment string) func(string, []llmwire.Message) *llmwire.Response {
	return func(_ string, messages []llmwire.Message) *llmwire.Response {
		if isCompactionInstruction(messages) {
			return textReply("## Goal\ncontinue after the wait")
		}
		if hasUserContaining(messages, "WAITED_CHILD") {
			return textReply("child result")
		}
		waited := hasToolResultFor(messages, tool.IDTask) || hasToolResultFor(messages, tool.IDSleep)
		switch {
		case !waited && wait == "task":
			return afterWaitTask("wait", "WAITED_CHILD")
		case !waited:
			return callReply("wait", tool.IDSleep, `{"duration":"1h","reason":"wait before continuing"}`)
		case moment == "bash" && !hasToolResultFor(messages, "bash"):
			command := "echo once >> '" + f.path + "'; sleep 60"
			return callReply("held", "bash", `{"command":`+mustQuoteJSON(command)+`}`)
		case moment == "model" || (moment == "check" && lastAssistantTextDTO(messages) == afterWaitAnswer):
			f.reached <- struct{}{}
			<-f.release
		}
		return textReply(afterWaitAnswer)
	}
}

func afterWaitTask(callID, prompt string) *llmwire.Response {
	return callReply(callID, tool.IDTask,
		`{"prompt":`+mustQuoteJSON(prompt)+`,"description":"delegated work","subagent_type":"general"}`)
}

func cutAfterWait(t *testing.T, f *afterWaitFixture, cut string) *harness {
	t.Helper()
	if cut == "agent loss" {
		previous := f.treeAgent(f.root)
		f.loseAgent(f.root)
		waitForScenarioSignal(t, previous.gone, "the old agent ended")
		closeOnce(f.release)
		return f.harness
	}
	opts := f.opts
	if cut == "crash" {
		opts.dbPath = snapshotAfterWait(t, f.harness)
	}
	f.shutdown()
	closeOnce(f.release)
	return startAfterWaitHarness(t, opts)
}

func snapshotAfterWait(t *testing.T, h *harness) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "crash.db")
	_, err := h.db.ExecContext(h.ctx, "VACUUM INTO ?", path)
	require.NoError(t, err)
	return path
}

func startAfterWaitHarness(t *testing.T, opts harnessOptions) *harness {
	t.Helper()
	h := newHarness(t, opts)
	require.NoError(t, h.mgr.Start(h.ctx))
	return h
}

func waitForOwnedSleep(t *testing.T, h *harness, id int64) {
	t.Helper()
	h.waitUntil("the sleep is suspended", func() bool {
		rows, err := h.schedules.ListSchedules(h.ctx, id)
		return err == nil && len(rows) == 1 && !h.mgr.HasActiveLoop(id) &&
			h.session(id).Status == sessionwire.SessionStatusSuspended
	})
}

func fireOwnedSleep(t *testing.T, h *harness, id int64) {
	t.Helper()
	_, err := h.db.ExecContext(h.ctx, "UPDATE schedules SET one_shot_at = ? WHERE session_id = ?",
		time.Now().Add(-time.Second).UTC(), id)
	require.NoError(t, err)
	executor := schedule.NewExecutor(h.schedules, h.mgr)
	executor.Start(h.ctx)
	t.Cleanup(executor.Stop)
}

func assertAfterWaitOwnership(t *testing.T, h *harness, root int64, ids ...int64) {
	t.Helper()
	for _, id := range ids {
		h.waitUntil("the recovered session is at rest", func() bool {
			pending, err := h.store.ListPending(h.ctx, id)
			return err == nil && len(pending) == 0 && !h.mgr.HasActiveLoop(id) && !h.mgr.parks.active(root)
		})
		record := h.session(id)
		if record.Status == sessionwire.SessionStatusError {
			continue
		}
		owners, err := h.mgr.callOwners(h.ctx, id)
		require.NoError(t, err)
		assert.Equal(t, len(owners) > 0, record.Status == sessionwire.SessionStatusSuspended,
			"session %d is suspended exactly while it owes an owned result", id)
	}
}
