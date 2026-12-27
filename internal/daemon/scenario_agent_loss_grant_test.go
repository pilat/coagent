package daemon

import (
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/llmwire"
)

func TestScenario_AGrantEndsWithItsAgent(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	var calls atomic.Int32
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
			return textReply("discarded answer")
		}
		if hasToolResultFor(messages, "config_read") {
			return textReply("old grant was refused")
		}
		return callReply("read-after-loss", "config_read", `{}`)
	}})
	collector := h.collect()
	root := h.send("/config inspect the configuration", nil)
	waitForScenarioSignal(t, entered, "configuration grant is open in the first run")
	h.loseAgent(root)
	collector.waitIdleAfter(root, "old grant was refused")
	assert.Contains(
		t,
		lastToolResultContent(h.messages(root), "config_read"),
		"current user message beginning with /config",
	)
	assert.Zero(t, recoveryErrorCount(collector, root))
	assert.Equal(t, 0, h.countOutbox(root, func(text string) bool { return text == "/config was not changed" }))
}
