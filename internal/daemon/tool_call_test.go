package daemon

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/tool"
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
}

func TestTrailArguments_NameAParameterOfTheirTool(t *testing.T) {
	var mu sync.Mutex
	var schemas []llmwire.ToolSchema

	h := newHarness(t, harnessOptions{
		memories: true,
		respond:  trivialRespond,
		configure: func(cfg *config.Config) {
			cfg.UnifiedConfig = &config.UnifiedConfig{}
			cfg.UnifiedConfig.Tools.Search = config.SearchToolConfig{
				Provider: config.SearchProviderTavily,
				APIKey:   "trail-test-key",
			}
		},
		observeRequest: func(request providerRequest) {
			mu.Lock()
			defer mu.Unlock()

			if len(schemas) == 0 {
				for _, entry := range request.Tools {
					schemas = append(schemas, entry.Function)
				}
			}
		},
	})
	root := modeRoot(t, h)
	h.say(root, "check the trail arguments")
	h.waitAnswer(root, "done")
	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, schemas)
	seen := make(map[string]bool)

	for _, schema := range schemas {
		var definition struct {
			Properties map[string]json.RawMessage `json:"properties"`
		}
		require.NoError(t, json.Unmarshal(schema.Parameters, &definition))
		parameters := make(map[string]string)

		for name := range definition.Properties {
			parameters[name] = name
		}

		arguments, err := json.Marshal(parameters)
		require.NoError(t, err)
		line := tool.TrailLine(llmwire.ToolCall{
			Name:      schema.Name,
			Arguments: arguments,
		}, "", func(value string) string { return value })
		if line.Argument != "" {
			assert.Contains(t, definition.Properties, line.Argument, schema.Name)
			seen[schema.Name] = true
		}
	}

	for _, name := range []string{
		"bash", "edit", "read", "send_file", "write", "ls", "glob", "grep",
		"webfetch", "websearch", "skill", "task", "list_sessions", "send_to_session", "spawn_session",
	} {
		assert.True(t, seen[name], name)
	}
	assert.Len(t, seen, 15)
}

func TestToolCall_ArgumentsMaskJSONStrings(t *testing.T) {
	htmlArguments, err := json.Marshal(map[string]string{"value": "token&tail"})
	require.NoError(t, err)

	for _, tc := range []struct {
		name      string
		secret    string
		arguments string
		want      string
	}{
		{
			name:      "line break",
			secret:    "line\nbreak",
			arguments: `{"value":"line\nbreak"}`,
			want:      `{"value":"[REDACTED]"}`,
		},
		{
			name:      "HTML escaping",
			secret:    "token&tail",
			arguments: string(htmlArguments),
			want:      `{"value":"[REDACTED]"}`,
		},
		{
			name:      "ordinary letter escape",
			secret:    "token&tail",
			arguments: `{"value":"\u0074oken\u0026tail"}`,
			want:      `{"value":"[REDACTED]"}`,
		},
		{
			name:      "quote and backslash",
			secret:    `quote"\tail`,
			arguments: `{"value":"quote\"\\tail"}`,
			want:      `{"value":"[REDACTED]"}`,
		},
		{
			name:      "stored spelling",
			secret:    "token&tail",
			arguments: `{ "z" : "token\u0026tail", "n":12345678901234567890, "a":"\u0041\/B", "b":"<keep>&" }`,
			want:      `{ "z" : "[REDACTED]", "n":12345678901234567890, "a":"\u0041\/B", "b":"<keep>&" }`,
		},
		{
			name:      "no secret",
			secret:    "token&tail",
			arguments: `{ "z":"\u0041\/B", "n":12345678901234567890, "a":"<keep>&" }`,
			want:      `{ "z":"\u0041\/B", "n":12345678901234567890, "a":"<keep>&" }`,
		},
		{
			name:      "incomplete document",
			secret:    "token&tail",
			arguments: `{"value":"token\u0026tail","next":"cut`,
			want:      `{"value":"[REDACTED]","next":"cut`,
		},
		{
			name:      "invalid literal",
			secret:    "token&tail",
			arguments: `{"bad":"\q","value":"token\u0026tail"}`,
			want:      `{"bad":"\q","value":"[REDACTED]"}`,
		},
		{
			name:      "backslash before raw line break",
			secret:    "token&tail",
			arguments: `{"bad":"\` + "\n" + `","value":"token\u0026tail"}`,
			want:      `{"bad":"\` + "\n" + `","value":"[REDACTED]"}`,
		},
		{
			name:      "raw secret after raw line break",
			secret:    "token&tail",
			arguments: `{"bad":"\` + "\n" + `","value":"token&tail"}`,
			want:      `{"bad":"\` + "\n" + `","value":"[REDACTED]"}`,
		},
		{
			name:      "HTML escape matches a secret",
			secret:    "0026",
			arguments: `{"value":"0026&"}`,
			want:      `{"value":"[REDACTED]&"}`,
		},
		{
			name:      "outside a string",
			secret:    "token&tail",
			arguments: `not JSON token&tail`,
			want:      `not JSON [REDACTED]`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logger.SetRedactedValues([]string{tc.secret})
			t.Cleanup(func() { logger.SetRedactedValues(nil) })
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			root := h.createRoot(nil)
			stored := seedProcessCalls(t, h, root, []llmwire.ToolCall{{
				ID:        "escaped",
				Name:      "read",
				Arguments: []byte(tc.arguments),
			}})
			detail, readErr := toolCallController(t, h).ToolCall(h.ctx, root, "escaped", 10000)
			require.NoError(t, readErr)
			assert.Equal(t, tc.want, detail.Arguments.Text, "masked arguments preserve other stored bytes")
			assert.NotContains(t, detail.Arguments.Text, tc.secret, "raw text leaks the secret")

			for _, value := range decodedArgumentStrings(detail.Arguments.Text) {
				assert.NotContains(t, value, tc.secret, "decoded string leaks the secret")
			}

			messages, readErr := h.store.CallMessages(h.ctx, []int64{root}, []string{"escaped"})
			require.NoError(t, readErr)
			require.Len(t, messages, 1)
			assert.JSONEq(t, string(stored), string(messages[0].ToolCalls))
		})
	}
}
