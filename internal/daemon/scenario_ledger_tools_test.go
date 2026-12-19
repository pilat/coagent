package daemon

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestHarnessScenario_LedgerToolResultsKeepTheirText(t *testing.T) {
	t.Run("schedules", ledgerScheduleTexts)
	t.Run("sleep", ledgerSleepTexts)
	t.Run("mcp registry", ledgerMCPTexts)
	t.Run("budget", ledgerBudgetTexts)
	t.Run("memory", ledgerMemoryTexts)
}

func ledgerScheduleTexts(t *testing.T) {
	h, calls, root := newLedgerTextHarness(t, harnessOptions{})
	runLedgerTextCalls(h, calls, root, "create schedule", scriptCall{
		id:     "create",
		name:   tool.IDSchedule,
		params: `{"action":"create","cron":"0 9 1 1 *"}`,
	})
	rows, err := h.schedules.ListSchedules(h.ctx, root)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	row := rows[0]
	var createdAt time.Time
	require.NoError(
		t,
		h.db.QueryRowContext(h.ctx, "SELECT created_at FROM schedules WHERE id = ?", row.ID()).Scan(&createdAt),
	)
	parsed, err := cron.ParseStandard(row.CronExpr())
	require.NoError(t, err)
	next := parsed.Next(createdAt).In(time.Local).Format("2006-01-02 15:04 MST")
	list := fmt.Sprintf("- id=%d cron=%q\n", row.ID(), row.CronExpr())
	assertLedgerText(t, h, root, "create", fmt.Sprintf(
		"Schedule created: id=%d cron=\"0 9 1 1 *\" next_fire=%s (%s)\n\nActive schedules:\n%s",
		row.ID(), next, time.Local.String(), list,
	))
	runLedgerTextCalls(h, calls, root, "list and cancel", []scriptCall{
		{
			id:     "list",
			name:   tool.IDSchedule,
			params: `{"action":"list"}`,
		},
		{
			id:     "cancel",
			name:   tool.IDSchedule,
			params: fmt.Sprintf(`{"action":"cancel","id":%d}`, row.ID()),
		},
		{
			id:     "unknown",
			name:   tool.IDSchedule,
			params: `{"action":"cancel","id":999999}`,
		},
		{
			id:     "cron",
			name:   tool.IDSchedule,
			params: `{"action":"create","cron":"bad"}`,
		},
		{
			id:     "fresh",
			name:   tool.IDSchedule,
			params: `{"action":"create","cron":"* * * * *","fresh":true}`,
		},
	}...)
	assertLedgerText(t, h, root, "list", list)
	assertLedgerText(t, h, root, "cancel", fmt.Sprintf("Schedule %d cancelled.", row.ID()))
	assertLedgerText(t, h, root, "unknown",
		"Error: execute tool schedule: cancel schedule: remove schedule: schedule 999999 not found")
	assertLedgerText(t, h, root, "cron",
		`Error: execute tool schedule: invalid cron expression "bad": expected exactly 5 fields, found 1: [bad]`)
	assertLedgerText(t, h, root, "fresh",
		"Error: execute tool schedule: a fresh schedule requires a prompt (the context is wiped on each tick)")
}

func ledgerSleepTexts(t *testing.T) {
	h, calls, root := newLedgerTextHarness(t, harnessOptions{})
	runLedgerTextCalls(h, calls, root, "invalid sleep", scriptCall{
		id:     "invalid-sleep",
		name:   tool.IDSleep,
		params: `{"duration":"bad"}`,
	})
	assertLedgerText(t, h, root, "invalid-sleep",
		`Error: execute tool sleep: parse duration: invalid duration "bad": not a Go duration or RFC3339 timestamp`)
	release := make(chan struct{})
	defer closeOnce(release)
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "LEDGER_CHILD") {
			<-release

			return textReply("child done")
		}

		if hasUserContaining(messages, "<subagent_completion>") || hasToolResultFor(messages, tool.IDSleep) {
			return textReply("ledger done")
		}

		if hasToolResultFor(messages, tool.IDTask) {
			return callReply("guarded", tool.IDSleep, `{"duration":"bad"}`)
		}

		return callReply("child", tool.IDTask,
			`{"prompt":"LEDGER_CHILD","description":"ledger child","subagent_type":"general","background":true}`)
	}
	background := newHarness(t, harnessOptions{respond: respond})
	parent := background.ask("start background work", "ledger done")
	assertLedgerText(t, background, parent, "guarded",
		"Error: execute tool sleep: sleep is unavailable while background completion is pending; do not poll. "+
			"Do not poll with sleep or another timer. Continue only useful independent work. "+
			"When none remains, briefly report what is still running and end the response; the result arrives automatically in a later turn")
	rows, err := background.schedules.ListSchedules(background.ctx, parent)
	require.NoError(t, err)
	assert.Empty(t, rows)
	closeOnce(release)
	link := background.waitLink(parent, "child")
	background.waitDelivered(link.ChildID)
}

func ledgerMCPTexts(t *testing.T) {
	fake := newFakeMCPServer(t, "ledger pong", false)
	params := map[string]any{
		"name":    "ledger",
		"scope":   "project",
		"command": fake.path,
		"args":    fake.args(),
		"env":     map[string]string{"ZEBRA": "private-z", "ALPHA": "private-a"},
	}
	raw, err := json.Marshal(params)
	require.NoError(t, err)
	h, calls, root := newLedgerTextHarness(t, harnessOptions{})
	runLedgerTextCalls(h, calls, root, "/config add server", scriptCall{
		id:     "add",
		name:   tool.IDMCPAdd,
		params: string(raw),
	})
	receipt := `Added MCP server "ledger" in project scope. Takes effect from the next run.`
	assertLedgerText(t, h, root, "add", receipt)
	assert.Equal(t, 1, h.countOutbox(root, func(content string) bool { return content == receipt }))
	runLedgerTextCalls(h, calls, root, "/config duplicate server", scriptCall{
		id:     "duplicate",
		name:   tool.IDMCPAdd,
		params: string(raw),
	})
	assertLedgerText(t, h, root, "duplicate",
		`Error: execute tool mcp_add: add mcp server: mcp server already exists: "ledger" in project scope`)
	runLedgerTextCalls(h, calls, root, "/config wrong scope", scriptCall{
		id:     "scope",
		name:   tool.IDMCPDisable,
		params: `{"name":"ledger","scope":"global"}`,
	})
	assertLedgerText(
		t,
		h,
		root,
		"scope",
		`Error: execute tool mcp_disable: disable mcp server: mcp server not found: "ledger" in global scope (it exists in project scope)`,
	)
	runLedgerTextCalls(h, calls, root, "list servers", scriptCall{
		id:     "mcp-list",
		name:   tool.IDMCPList,
		params: `{}`,
	})
	assertLedgerText(t, h, root, "mcp-list", "Global:\n  (none)\n\nThis project:\n  ledger [enabled]: "+
		fake.path+" "+strings.Join(fake.args(), " ")+" (env: ALPHA, ZEBRA)")
}

func ledgerBudgetTexts(t *testing.T) {
	h, calls, root := newLedgerTextHarness(t, harnessOptions{configure: withSubagentModelCandidates})
	runLedgerTextCalls(h, calls, root, "get budget", scriptCall{
		id:     "get-empty",
		name:   "set_budget",
		params: `{"action":"get"}`,
	})
	assertLedgerText(t, h, root, "get-empty", "No budget is configured.")
	runLedgerTextCalls(h, calls, root, "/budget arm checkpoint", []scriptCall{
		{
			id:     "arm",
			name:   "set_budget",
			params: `{"action":"set","cost_usd":5,"duration":"90.5s"}`,
		},
		{
			id:     "get",
			name:   "set_budget",
			params: `{"action":"get"}`,
		},
	}...)
	assertLedgerText(t, h, root, "arm", "Budget armed (generation 1).")
	assertLedgerText(t, h, root, "get", "Budget armed (generation 1).")
	assert.Equal(t, 1, h.countOutbox(root, func(content string) bool {
		return content == "Budget armed: $5.000000 additional persisted cost or 1m30.5s wall time"
	}))
	record, err := h.store.Get(h.ctx, root)
	require.NoError(t, err)
	require.NotNil(t, record.DurationSeconds)
	assert.Equal(t, int64(90), *record.DurationSeconds)
	runLedgerTextCalls(h, calls, root, "/budget clear checkpoint", scriptCall{
		id:     "clear",
		name:   "set_budget",
		params: `{"action":"clear"}`,
	})
	assertLedgerText(t, h, root, "clear", "Budget released (generation 1).")
	assert.Equal(t, 1, h.countOutbox(root, func(content string) bool { return content == "Budget cleared" }))
}

func ledgerMemoryTexts(t *testing.T) {
	h, calls, root := newLedgerTextHarness(t, harnessOptions{memories: true})
	runLedgerTextCalls(h, calls, root, "remember preference", scriptCall{
		id:     "save",
		name:   "memory_save",
		params: `{"text":"Keep ledger receipts exact."}`,
	})
	var id int64
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		"SELECT id FROM memories WHERE project_id = ?", h.projectID).Scan(&id))
	assertLedgerText(
		t,
		h,
		root,
		"save",
		fmt.Sprintf("[Memory save]\nSaved memory %d (1/50): Keep ledger receipts exact.", id),
	)
	runLedgerTextCalls(h, calls, root, "forget preference", []scriptCall{
		{
			id:     "delete",
			name:   "memory_delete",
			params: fmt.Sprintf(`{"id":%d}`, id),
		},
		{
			id:     "missing-memory",
			name:   "memory_delete",
			params: `{"id":999999}`,
		},
	}...)
	assertLedgerText(
		t,
		h,
		root,
		"delete",
		fmt.Sprintf("[Memory delete]\nDeleted memory %d. Remaining memories (0):\n(none)", id),
	)
	assertLedgerText(t, h, root, "missing-memory",
		"Error: execute tool memory_delete: delete memory: memory 999999 not found")
}

func newLedgerTextHarness(t *testing.T, options harnessOptions) (*harness, *[]scriptCall, int64) {
	t.Helper()
	calls := new([]scriptCall)
	options.respond = func(_ string, messages []llmwire.Message) *llmwire.Response {
		for _, call := range *calls {
			if toolResultForCallID(messages, call.id) == nil {
				return callReply(call.id, call.name, call.params)
			}
		}

		return textReply("ledger done")
	}
	h := newHarness(t, options)
	root := h.ask("initialize ledger session", "ledger done")

	return h, calls, root
}

func runLedgerTextCalls(h *harness, calls *[]scriptCall, root int64, prompt string, next ...scriptCall) {
	h.t.Helper()
	*calls = next
	h.reply(root, prompt, "ledger done")
	require.NoError(h.t, llmtest.ValidateToolPairing(h.messages(root)))
}

func assertLedgerText(t *testing.T, h *harness, root int64, callID, want string) {
	t.Helper()
	result := toolResultForCallID(h.messages(root), callID)
	require.NotNil(t, result, callID)
	assert.Equal(t, want, result.Content, callID)
}
