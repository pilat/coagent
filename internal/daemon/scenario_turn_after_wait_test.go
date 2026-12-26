package daemon

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_ATurnCutAfterAWaitGoesOn(t *testing.T) {
	tests := []struct {
		wait   string
		moment string
		cut    string
	}{
		{wait: "task", moment: "model", cut: "crash"},
		{wait: "task", moment: "bash", cut: "crash"},
		{wait: "task", moment: "check", cut: "crash"},
		{wait: "sleep", moment: "model", cut: "crash"},
		{wait: "sleep", moment: "bash", cut: "crash"},
		{wait: "sleep", moment: "check", cut: "crash"},
		{wait: "compact", moment: "model", cut: "crash"},
		{wait: "compact", moment: "bash", cut: "crash"},
		{wait: "compact", moment: "check", cut: "crash"},
		{wait: "task", moment: "model", cut: "restart"},
		{wait: "sleep", moment: "bash", cut: "restart"},
		{wait: "compact", moment: "check", cut: "restart"},
		{wait: "task", moment: "check", cut: "agent loss"},
		{wait: "sleep", moment: "model", cut: "agent loss"},
		{wait: "compact", moment: "bash", cut: "agent loss"},
	}
	for _, tt := range tests {
		t.Run(tt.wait+"/"+tt.moment+"/"+tt.cut, func(t *testing.T) {
			f := newAfterWaitFixture(t, tt.wait, tt.moment)
			h := cutAfterWait(t, f, tt.cut)
			h.waitUntil("the cut turn resumes and answers", func() bool {
				return h.countOutbox(f.root, func(text string) bool { return text == afterWaitAnswer }) == 1 &&
					!h.mgr.HasActiveLoop(f.root)
			})
			require.NoError(t, llmtest.ValidateToolPairing(h.messages(f.root)))
			assert.Equal(t, sessionwire.SessionStatusCompleted, h.session(f.root).Status)
			assertAfterWaitOwnership(t, h, f.root, f.root)
			if tt.moment == "bash" {
				data, err := os.ReadFile(f.path)
				require.NoError(t, err)
				assert.Equal(t, "once\n", string(data), "the interrupted command never executes twice")
			}
		})
	}
}

func TestScenario_ThreeLossesAfterAWaitStopTheTree(t *testing.T) {
	f := newAfterWaitFixture(t, "task", "model")
	for loss := range agentLossLimit {
		f.loseAgent(f.root)
		if loss < agentLossLimit-1 {
			waitForScenarioSignal(t, f.reached, "the replacement agent's provider request")
		}
	}
	f.waitUntil("the third loss reports its single error", func() bool {
		return len(lossErrorRows(f.harness, f.root)) == 1 && !f.mgr.HasActiveLoop(f.root)
	})
	want := "⚠️ Session error: the session's agent ended unexpectedly three times in a row\n\n" +
		"The session is still alive — send a message to retry."
	assert.Equal(t, []string{want}, lossErrorRows(f.harness, f.root))
	assert.Nil(t, f.treeAgent(f.root))
	assertAfterWaitOwnership(t, f.harness, f.root, f.root)
}
