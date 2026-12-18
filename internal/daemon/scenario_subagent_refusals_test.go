package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool"
)

func TestHarnessScenario_TaskRefusalsKeepTheirText(t *testing.T) {
	cases := []struct {
		name    string
		params  string
		prepare func(*testing.T, *harness, int64) int64
		want    string
	}{
		{
			name:   "nesting limit",
			params: `{"prompt":"one more child","description":"delegate again","subagent_type":"general"}`,
			prepare: func(_ *testing.T, h *harness, root int64) int64 {
				child := h.createChild(root, subagent.Link{TaskCallID: "depth-one", Depth: 1})
				return h.createChild(child, subagent.Link{TaskCallID: "depth-two", Depth: 2})
			},
			want: "Error: execute tool task: spawn subagent: guard child spawn: subagent nesting limit reached (depth 3): do this work inline instead of delegating further",
		},
		{
			name:   "foreground capacity",
			params: `{"prompt":"one more child","description":"delegate again","subagent_type":"general"}`,
			prepare: func(t *testing.T, h *harness, root int64) int64 {
				for i := range maxChildren {
					parent := int64(10_000 + i)
					require.True(t, h.mgr.runners.tryAdmit(true, parent))
					t.Cleanup(func() { h.mgr.runners.release(true, parent) })
				}
				return root
			},
			want: "Error: execute tool task: spawn subagent: guard child spawn: start child runner: session capacity reached",
		},
		{
			name:   "unsupported effort",
			params: `{"prompt":"child work","description":"delegate work","subagent_type":"general","model":"fast","effort":"extreme"}`,
			want:   `Error: execute tool task: spawn subagent: guard child spawn: spawn subagent on model fast: model fast does not accept reasoning level "extreme" (accepts: low, high)`,
		},
		{
			name:   "model refusal precedes missing skill",
			params: `{"skill":"missing-skill","description":"delegate work","subagent_type":"general","model":"plain"}`,
			want:   `Error: execute tool task: model "plain" is not an advertised tagged subagent candidate`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, harnessOptions{
				configure: withSubagentModelCandidates,
				respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
					if hasToolResultFor(messages, tool.IDTask) {
						return textReply("refusal observed")
					}
					return callReply("refused-task", tool.IDTask, tc.params)
				},
			})
			caller := h.createRoot(nil)
			if tc.prepare != nil {
				caller = tc.prepare(t, h, caller)
			}
			h.say(caller, "attempt refused task")
			h.waitAnswer(caller, "refusal observed")
			result := toolResultForCallID(h.messages(caller), "refused-task")
			require.NotNil(t, result)
			assert.True(t, result.ToolError)
			assert.Equal(t, tc.want, result.Content)
		})
	}
}
