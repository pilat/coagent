package daemon

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestHarnessScenario_AGatedToolBesideAnotherCallIsRefused(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasToolResultFor(messages, tool.IDConfigEdit) {
			return textReply("both refused")
		}

		return assistantCalls("", llmwire.ToolCall{
			ID:        "gated-sibling",
			Name:      tool.IDConfigEdit,
			Arguments: configEditArgs(configEditCandidate),
		}, llmwire.ToolCall{
			ID:        "ordinary-sibling",
			Name:      "ls",
			Arguments: []byte(`{"path":"."}`),
		})
	}})
	root := h.ask("/config change the configuration", "both refused")
	messages := h.messages(root)
	assert.Contains(t, lastToolResultContent(messages, tool.IDConfigEdit), "must be invoked alone")
	assert.Contains(t, lastToolResultContent(messages, "ls"), "must be invoked alone")
	pending, err := h.mgr.applier.Ops().LoadPending()
	require.NoError(t, err)
	assert.Nil(t, pending)
	assert.Equal(t, 1, h.countOutbox(root, func(content string) bool { return content == "/config was not changed" }))
}

func TestHarnessScenario_StopInACommandTurnSaysNothing(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once

	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "after the stop") {
			if hasToolResultFor(messages, tool.IDConfigRead) {
				return textReply("read refused after stop")
			}

			return callReply("read-after-stop", tool.IDConfigRead, `{}`)
		}

		once.Do(func() { close(entered) })
		<-release

		return textReply("discarded")
	}})
	defer closeOnce(release)
	root := h.send("/config inspect the configuration", nil)
	requireBarrierSignal(t, entered, "command turn did not reach the model")
	h.say(root, "/stop")
	h.waitUntil("command run stopped", func() bool {
		return !h.mgr.HasActiveLoop(root) && h.session(root).Status == sessionwire.SessionStatusStopped
	})
	h.reply(root, "inspect after the stop", "read refused after stop")
	assert.Contains(t, lastToolResultContent(h.messages(root), tool.IDConfigRead),
		sessionwire.CommandTurnRefusalText(tool.ConfigCommand))
	assert.Zero(
		t,
		h.countOutbox(root, func(content string) bool { return strings.Contains(content, "was not changed") }),
	)
}

func TestHarnessScenario_AGrantEndsWithItsRun(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "later plain request") {
			if hasToolResultFor(messages, tool.IDSetBudget) {
				return textReply("later change refused")
			}

			return callReply("budget-next-run", tool.IDSetBudget, `{"action":"set","duration":"1m"}`)
		}

		return textReply("no change requested")
	}})
	root := h.ask("/budget consider a checkpoint", "no change requested")
	h.reply(root, "later plain request", "later change refused")
	assert.Contains(t, lastToolResultContent(h.messages(root), tool.IDSetBudget),
		sessionwire.CommandTurnRefusalText(tool.BudgetCommand))
	assert.Equal(t, 1, h.countOutbox(root, func(content string) bool { return content == "/budget was not changed" }))
	_, err := h.store.Get(h.ctx, root)
	require.ErrorIs(t, err, budget.ErrNotFound)
}

func TestHarnessScenario_AFailedChangeKeepsTheTurnOpen(t *testing.T) {
	configDir := newApplyConfigDir(t)
	d := newApplyDaemonWith(t, filepath.Join(t.TempDir(), "apply.db"), configDir,
		func(_ string, messages []llmwire.Message) *llmwire.Response {
			switch countToolResultsFor(messages, tool.IDConfigEdit) {
			case 0:
				return callReply(
					"refused-document",
					tool.IDConfigEdit,
					string(configEditArgs("providers: [unclosed\n")),
				)
			case 1:
				return callReply("accepted-document", tool.IDConfigEdit, string(configEditArgs(configEditCandidate)))
			default:
				return textReply("corrected change applied")
			}
		},
	)
	root := d.ask("/config apply the model ordering", "corrected change applied")
	messages := d.messages(root)
	assert.Contains(t, toolResultForCallID(messages, "refused-document").Content, "unchanged")
	assert.Contains(t, toolResultForCallID(messages, "accepted-document").Content, "Config applied")
	assert.Equal(t, 1, d.countOutbox(root, func(content string) bool {
		return content == "Config applied — the daemon restarts to load it."
	}))
	assert.Zero(
		t,
		d.countOutbox(root, func(content string) bool { return strings.Contains(content, "was not changed") }),
	)
}

func TestHarnessScenario_AConfigReceiptStandsBeforeTheNextReply(t *testing.T) {
	for _, name := range []string{tool.IDConfigEdit, tool.IDMCPAdd} {
		t.Run(name, func(t *testing.T) {
			configDir := newApplyConfigDir(t)
			d := newApplyDaemonWith(t, filepath.Join(t.TempDir(), "apply.db"), configDir,
				func(_ string, messages []llmwire.Message) *llmwire.Response {
					if hasToolResultFor(messages, name) {
						return textReply("change complete")
					}

					arguments := configEditArgs(configEditCandidate)
					if name == tool.IDMCPAdd {
						arguments = []byte(`{"name":"receipt-server","scope":"project","command":"never-launched"}`)
					}

					return assistantCalls("Before the change", llmwire.ToolCall{
						ID:        "receipt-change",
						Name:      name,
						Arguments: arguments,
					})
				},
			)
			root := d.ask("/config make the requested change", "change complete")
			var inputID int64

			err := d.db.QueryRowContext(d.ctx,
				"SELECT MAX(id) FROM session_inbox WHERE session_id = ? AND source = 'user'", root).Scan(&inputID)
			require.NoError(t, err)
			expected := "Config applied — the daemon restarts to load it."
			if name == tool.IDMCPAdd {
				expected = `Added MCP server "receipt-server" in project scope. Takes effect from the next run.`
			}

			var before int64
			var after int64
			var receipts []outboxRow

			for _, row := range d.outbox(root) {
				if strings.HasPrefix(row.Content, "Before the change") {
					before = row.ID
				}

				if row.Content == "change complete" {
					after = row.ID
				}

				if row.SourceKey == sessionwire.ActivationAppliedKey(inputID) {
					receipts = append(receipts, row)
				}
			}

			require.Len(t, receipts, 1)
			assert.Equal(t, expected, receipts[0].Content)
			assert.Positive(t, before)
			assert.Greater(t, receipts[0].ID, before)
			assert.Greater(t, after, receipts[0].ID)
		})
	}
}
