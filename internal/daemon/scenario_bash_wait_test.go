package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/subagent"
)

func TestHarnessScenario_BashLongWaitIsRefusedWhileAProcessIsPending(t *testing.T) {
	release := filepath.Join(t.TempDir(), "release")
	respond := func(_ string, messages []llmwire.Message) *llmwire.Response {
		switch {
		case hasUserContaining(messages, "<process_completion>"):
			return textReply("the build finished")
		case toolResultForCallID(messages, "probe-build") != nil:
			return textReply("the build is still running")
		case toolResultForCallID(messages, "start-build") != nil:
			return callReply("probe-build", "bash", `{"command":"sleep 240; ls node_modules | wc -l"}`)
		default:
			command := "while [ ! -f '" + release + "' ]; do sleep 0.05; done; printf done"
			return callReply("start-build", "bash", `{"command":`+mustQuoteJSON(command)+`,"background":true}`)
		}
	}
	h := newHarness(t, harnessOptions{respond: respond})
	installScenarioProcessService(t, h)
	collector := h.collect()
	root := h.send("start the build", nil)
	collector.waitMessage(root, "the build is still running")
	h.waitAnswer(root, "")
	probe := toolResultForCallID(h.messages(root), "probe-build")
	require.NotNil(t, probe)
	assert.Contains(t, probe.Content, "this command starts with a long wait: sleep is unavailable")
	_, err := h.mgr.schedules.SleepTool(root).Execute(h.ctx, []byte(`{"duration":"20ms"}`))
	require.Error(t, err)
	assert.Contains(t, probe.Content, err.Error())
	var count int
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		`SELECT COUNT(*) FROM background_processes WHERE session_id = ?`, root).Scan(&count))
	assert.Equal(t, 1, count, "the refused probe must not start a process")
	require.NoError(t, os.WriteFile(release, []byte("go"), 0o644))
	collector.waitMessage(root, "the build finished")
	assert.True(t, hasUserContaining(h.messages(root), "<process_completion>"))
}

func TestScenario_StoppedSubagentNoLongerBlocksSleep(t *testing.T) {
	for _, name := range []string{"stop_subagent", "human stop"} {
		t.Run(name, func(t *testing.T) {
			h, root, child, _ := stopChildFixture(t, false)
			sleep := h.mgr.schedules.SleepTool(root)
			params := []byte(`{"duration":"20ms"}`)
			_, err := sleep.Execute(h.ctx, params)
			require.ErrorContains(t, err, "sleep is unavailable while background completion is pending")
			if name == "stop_subagent" {
				_, err = h.mgr.StopChild(h.ctx, root, child)
			} else {
				err = h.mgr.sendToSession(h.ctx, root, "/stop")
			}
			require.NoError(t, err)
			h.waitUntil("child stopped", func() bool {
				return h.link(child).State == subagent.StateStopped &&
					h.session(child).Status == sessionstore.SessionStatusStopped
			})
			assert.Zero(t, h.link(child).DeliveredAt, "a stopped child owes no completion")
			result, err := sleep.Execute(h.ctx, params)
			require.NoError(t, err)
			assert.Equal(t, "Sleep completed (20ms).", result.Output)
		})
	}
}
