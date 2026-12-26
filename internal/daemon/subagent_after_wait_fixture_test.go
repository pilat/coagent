package daemon

import (
	"testing"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/tool"
)

func newSubagentAfterWaitFixture(t *testing.T) *afterWaitFixture {
	t.Helper()
	f := &afterWaitFixture{reached: make(chan struct{}, 16), release: make(chan struct{})}
	f.harness = newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		switch {
		case hasUserContaining(messages, "LEAF"):
			return textReply("leaf result")
		case hasUserContaining(messages, "MIDDLE") && hasToolResultFor(messages, tool.IDTask):
			f.reached <- struct{}{}
			<-f.release
			return textReply("middle finished its real work")
		case hasUserContaining(messages, "MIDDLE"):
			return afterWaitTask("leaf", "LEAF")
		case hasToolResultFor(messages, tool.IDTask):
			return textReply(afterWaitAnswer)
		default:
			return afterWaitTask("middle", "MIDDLE")
		}
	}})
	t.Cleanup(func() { closeOnce(f.release) })
	f.root = f.send("delegate a turn that waits", nil)
	waitForScenarioSignal(t, f.reached, "the subagent works after its own wait")
	return f
}
