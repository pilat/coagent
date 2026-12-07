package daemon

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
	"github.com/pilat/coagent/internal/transcript"
)

func TestHarnessScenario_ToolCallsOpenForARootAndItsSubagent(t *testing.T) {
	h := newHarness(t, harnessOptions{
		respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
			if hasUserContaining(messages, "OPEN_CHILD") {
				if hasToolResultFor(messages, "ls") {
					return textReply("child finished")
				}

				return callReply("child-ls", "ls", `{"path":"."}`)
			}

			for _, call := range []llmwire.ToolCall{
				{ID: "good", Name: "ls", Arguments: []byte(`{"path":"."}`)},
				{ID: "bad", Name: "unknown_tool", Arguments: []byte(`{}`)},
				{ID: "batch", Name: "batch", Arguments: []byte(`{"calls":[{"tool":"ls","params":{"path":"."}}]}`)},
				{ID: "spawn", Name: "task", Arguments: []byte(`{"prompt":"OPEN_CHILD","description":"open child","subagent_type":"general"}`)},
			} {
				if toolResultForCallID(messages, call.ID) == nil {
					return assistantCalls("Inspecting", call)
				}
			}

			return textReply("root finished")
		},
	})
	root := h.ask("open calls", "root finished")
	control := toolCallController(t, h)
	rows, err := control.ChatOutputs(h.ctx, "", root, 0, 100)
	require.NoError(t, err)

	states := map[string]string{}

	for _, row := range rows {
		for _, call := range row.ToolCalls {
			states[call.ID] = call.State
		}
	}

	assert.Equal(
		t,
		map[string]string{"good": "completed", "bad": "failed", "batch": "completed", "spawn": "completed"},
		states,
	)
	link := h.linkByCall(root, "spawn")
	require.NotNil(t, link)
	assert.Equal(t, "spawn", h.subagentOf(root, link.ChildID).TaskCallID)

	for _, tc := range []struct {
		owner           int64
		id, name, state string
	}{
		{owner: root, id: "good", name: "ls", state: "completed"},
		{owner: root, id: "bad", name: "unknown_tool", state: "failed"},
		{owner: root, id: "batch", name: "batch", state: "completed"},
		{owner: root, id: "spawn", name: "task", state: "completed"},
		{owner: link.ChildID, id: "child-ls", name: "ls", state: "completed"},
	} {
		detail, readErr := control.ToolCall(h.ctx, tc.owner, tc.id, 10000)
		require.NoError(t, readErr)
		assert.Equal(t, tc.name, detail.Call.Name)
		assert.Equal(t, tc.state, detail.Call.State)
		assert.NotEmpty(t, detail.Result.Text)
		assert.True(t, json.Valid([]byte(detail.Arguments.Text)))
	}
}

func TestToolCalls_OfAnOrchestratorMatchItsTrail(t *testing.T) {
	var target int64

	h := newHarness(t, harnessOptions{
		respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
			if hasUserContaining(messages, "send it") && !hasToolResultFor(messages, orchestrator.IDSendToSession) {
				return callReply(
					"send",
					orchestrator.IDSendToSession,
					fmt.Sprintf(`{"session_id":%d,"message":"hello target"}`, target),
				)
			}

			return textReply("done")
		},
	})
	h.startInboxWake()
	target = h.createRoot(nil)
	root := modeRoot(t, h)
	h.say(root, "send it")
	h.waitAnswer(root, "done")
	rows, err := toolCallController(t, h).ChatOutputs(h.ctx, "", root, 0, 100)
	require.NoError(t, err)

	var found bool

	for _, row := range rows {
		if row.Kind != "step" {
			continue
		}

		require.Len(t, row.ToolCalls, 1)
		call := row.ToolCalls[0]
		assert.Contains(t, row.Content, "→ "+call.Name+": `"+call.Argument+"`")
		assert.Equal(t, "hello target", call.Argument)
		found = true
	}

	assert.True(t, found)
	unified := &config.UnifiedConfig{}
	unified.Tools.Search = config.SearchToolConfig{Provider: config.SearchProviderTavily, APIKey: "trail-test-key"}
	ldr := loader.New()
	stack, err := builtin.BuildStack(h.ctx, builtin.StackConfig{
		WorkDir: t.TempDir(),
		Loader:  ldr,
		Todo:    todo.New(),
		Unified: unified,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = stack.Close() })
	registry := stack.Registry

	for _, candidate := range h.mgr.ownerTools(h.session(root), ldr) {
		registry.Register(candidate)
	}

	registry.Register(builtin.NewSkillTool(ldr))

	for _, candidate := range registry.List() {
		declarer, ok := candidate.(tool.TrailDeclarer)
		if !ok || declarer.TrailArgument().Param == "" {
			continue
		}

		stored, ok := trailRegistry().Get(candidate.ID()).(tool.TrailDeclarer)
		require.True(t, ok, candidate.ID())
		assert.Equal(t, declarer.TrailArgument(), stored.TrailArgument(), candidate.ID())
	}
}

func TestToolCall_IsBoundedAndSaysWhatItOmits(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	secret := "private-boundary-value"
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	args := `{"text":"界` + secret + `more"}`
	result := "界" + secret + "tail" + string([]byte{0xff})
	seedProcessCalls(t, h, root, []llmwire.ToolCall{{ID: "bounded", Name: "read", Arguments: []byte(args)}})
	seedCallResult(t, h, root, "bounded", result, false)
	control := toolCallController(t, h)

	for limit := 1; limit <= len(args)+5; limit++ {
		detail, err := control.ToolCall(h.ctx, root, "bounded", limit)
		require.NoError(t, err)

		for _, tc := range []struct {
			got controllerapi.ClippedText
			raw string
		}{
			{got: detail.Arguments, raw: args}, {got: detail.Result, raw: result},
		} {
			masked := strings.ToValidUTF8(logger.Redact(tc.raw), "�")
			end := min(limit, len(masked))

			for end > 0 && !utf8.ValidString(masked[:end]) {
				end--
			}

			assert.Equal(t, masked[:end], tc.got.Text)
			assert.Equal(t, int64(len(masked)-end), tc.got.OmittedBytes)
		}
	}
}

func TestToolCall_RefusesACallTheSessionDidNotMake(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root, other := h.createRoot(nil), h.createRoot(nil)
	child := h.createUnlinkedChild(root)

	for _, tc := range []struct {
		owner int64
		id    string
	}{
		{owner: root, id: "root"},
		{owner: child, id: "child"},
		{owner: other, id: "other"},
		{owner: root, id: "duplicate"},
		{owner: root, id: "duplicate"},
	} {
		seedProcessCalls(t, h, tc.owner, []llmwire.ToolCall{{ID: tc.id, Name: "ls", Arguments: []byte(`{}`)}})
	}

	control := toolCallController(t, h)

	for _, tc := range []struct {
		owner int64
		id    string
	}{
		{owner: root, id: "other"},
		{owner: root, id: "child"},
		{owner: child, id: "root"},
		{owner: root, id: "unknown"},
		{owner: root, id: "duplicate"},
	} {
		_, err := control.ToolCall(h.ctx, tc.owner, tc.id, 100)
		require.EqualError(t, err, "read tool call: tool call "+tc.id+" not found")
	}
}

func TestToolCall_SaysWhenItHasNoResult(t *testing.T) {
	h := newHarness(t, harnessOptions{
		respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
			return callReply("blocked", "sleep", `{"duration":"1h"}`)
		},
	})
	h.startInboxWake()
	root := h.send("wait", nil)
	h.waitUntil("sleep pending", func() bool {
		return countAssistantToolCallsFor(h.messages(root), "sleep") > 0 && !h.mgr.HasActiveLoop(root)
	})
	control := toolCallController(t, h)
	detail, err := control.ToolCall(h.ctx, root, "blocked", 10000)
	require.NoError(t, err)
	assert.Equal(t, controllerapi.ToolCallPending, detail.Call.State)
	assert.Empty(t, detail.Result.Text)
	h.say(root, "/stop")
	h.waitUntil("stop settled", func() bool { return toolResultForCallID(h.messages(root), "blocked") != nil })
	detail, err = control.ToolCall(h.ctx, root, "blocked", 10000)
	require.NoError(t, err)
	assert.Equal(t, controllerapi.ToolCallFailed, detail.Call.State)
	assert.Equal(t, toolResultForCallID(h.messages(root), "blocked").Content, detail.Result.Text)
}

func toolCallController(t *testing.T, h *harness) controllerapi.ChatFocusController {
	t.Helper()

	control, ok := newTestController(h.mgr).ForManager("alpha").(controllerapi.ChatFocusController)
	require.True(t, ok)

	return control
}

func seedCallResult(t *testing.T, h *harness, owner int64, call, content string, failed bool) {
	t.Helper()

	_, err := h.store.Commit(h.ctx, sessionstore.Commit{
		SessionID: owner,
		Messages: []*transcript.Message{{
			Role:       llmwire.RoleTool,
			ToolCallID: call,
			ToolName:   "read",
			Content:    content,
			ToolError:  failed,
		}},
	})
	require.NoError(t, err)
}
