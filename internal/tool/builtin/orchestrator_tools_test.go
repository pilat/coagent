package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/tool"
)

type hostCall struct {
	caller, target            int64
	filter, message           string
	project, worktree, prompt string
	model                     string
	effort                    string
	latest                    bool
}

type fakeHost struct {
	entries []orchestrator.Entry
	total   int
	err     error
	calls   []hostCall
	page    orchestrator.Page
	was     bool
	unread  bool
	ended   orchestrator.Ended
}

func (h *fakeHost) ListSessions(_ context.Context, caller int64, filter string) ([]orchestrator.Entry, int, error) {
	h.calls = append(h.calls, hostCall{caller: caller, filter: filter})
	return h.entries, h.total, h.err
}

func (h *fakeHost) SendToSession(_ context.Context, caller, target int64, message string) (int64, bool, error) {
	h.calls = append(h.calls, hostCall{caller: caller, target: target, message: message})
	return 25, h.unread, h.err
}

func (h *fakeHost) ReadSession(_ context.Context, caller, target int64, latest bool) (orchestrator.Page, error) {
	h.calls = append(h.calls, hostCall{caller: caller, target: target, latest: latest})
	return h.page, h.err
}

func (h *fakeHost) Subscribe(_ context.Context, caller, target int64) (int64, bool, error) {
	h.calls = append(h.calls, hostCall{caller: caller, target: target})

	return 25, h.unread, h.err
}

func (h *fakeHost) Unsubscribe(_ context.Context, caller, target int64) (int64, bool, error) {
	h.calls = append(h.calls, hostCall{caller: caller, target: target})

	return 25, h.was, h.err
}

func (h *fakeHost) StopSession(_ context.Context, caller, target int64) (orchestrator.Ended, error) {
	h.calls = append(h.calls, hostCall{caller: caller, target: target})
	return h.ended, h.err
}

func (h *fakeHost) KillSession(_ context.Context, caller, target int64) (orchestrator.Ended, error) {
	h.calls = append(h.calls, hostCall{caller: caller, target: target})
	return h.ended, h.err
}

func (h *fakeHost) SpawnSession(
	_ context.Context,
	caller int64,
	request orchestrator.SpawnRequest,
) (int64, string, error) {
	h.calls = append(h.calls, hostCall{
		caller:   caller,
		project:  request.Project,
		worktree: request.Worktree,
		prompt:   request.Prompt,
		model:    request.Model,
		effort:   request.Effort,
	})
	return 26, "api — login", h.err
}

func TestToolsValidateParameters(t *testing.T) {
	for _, tc := range []struct {
		id, args, want string
	}{
		{orchestrator.IDListSessions, `{`, "invalid parameters"},
		{orchestrator.IDListSessions, `{"filter":1}`, "invalid parameters"},
		{orchestrator.IDSendToSession, `{}`, "session_id is required"},
		{orchestrator.IDSendToSession, `{"session_id":-1,"message":"hi"}`, "session_id is required"},
		{orchestrator.IDSendToSession, `{"session_id":1.5,"message":"hi"}`, "invalid parameters"},
		{orchestrator.IDSendToSession, `{"session_id":"1","message":"hi"}`, "invalid parameters"},
		{orchestrator.IDSendToSession, `{"session_id":1,"message":true}`, "invalid parameters"},
		{orchestrator.IDSendToSession, `{"session_id":1}`, "message is required"},
		{orchestrator.IDSendToSession, `{"session_id":1,"message":" \t "}`, "message is required"},
		{orchestrator.IDSpawnSession, `{}`, "project is required"},
		{orchestrator.IDSpawnSession, `{"project":"  ","prompt":"hi"}`, "project is required"},
		{orchestrator.IDSpawnSession, `{"project":"api"}`, "prompt is required"},
		{orchestrator.IDSpawnSession, `{"project":"api","prompt":"\n "}`, "prompt is required"},
		{orchestrator.IDSpawnSession, `{"project":1,"prompt":"hi"}`, "invalid parameters"},
		{orchestrator.IDSpawnSession, `{"project":"api","worktree":1,"prompt":"hi"}`, "invalid parameters"},
		{orchestrator.IDSpawnSession, `{"project":"api","prompt":"hi","model":1}`, "invalid parameters"},
		{orchestrator.IDSpawnSession, `{"project":"api","prompt":"hi","effort":1}`, "invalid parameters"},
	} {
		t.Run(tc.id+tc.args, func(t *testing.T) {
			host := &fakeHost{}
			result, err := findTool(t, host, tc.id).Execute(t.Context(), json.RawMessage(tc.args))
			require.ErrorContains(t, err, tc.want)
			assert.Nil(t, result)
			assert.Empty(t, host.calls)
		})
	}
}

func TestToolsResultsAndHostArguments(t *testing.T) {
	for _, tc := range []struct {
		id, args, title, output string
		call                    hostCall
	}{
		{orchestrator.IDListSessions, `{"filter":"api"}`, "", `No sessions match "api".`, hostCall{caller: 12, filter: "api"}},
		{
			orchestrator.IDSendToSession, `{"session_id":13,"message":" hello\nthere "}`, "sent to #25",
			"Message queued for session #25. You get one signal when its turn is over; then read it with read_session.",
			hostCall{caller: 12, target: 13, message: " hello\nthere "},
		},
		{
			orchestrator.IDSpawnSession, `{"project":"api","worktree":"login","prompt":" solve login "}`, "spawned #26",
			"Started session #26 in api — login. You get one signal when its first turn is over; then read it with read_session.",
			hostCall{caller: 12, project: "api", worktree: "login", prompt: " solve login "},
		},
		{
			orchestrator.IDSpawnSession, `{"project":"api","prompt":"solve login","model":"fast"}`, "spawned #26",
			"Started session #26 in api — login. You get one signal when its first turn is over; then read it with read_session.",
			hostCall{caller: 12, project: "api", prompt: "solve login", model: "fast"},
		},
		{
			orchestrator.IDSpawnSession, `{"project":"api","prompt":"solve login","model":"fast","effort":"high"}`, "spawned #26",
			"Started session #26 in api — login. You get one signal when its first turn is over; then read it with read_session.",
			hostCall{caller: 12, project: "api", prompt: "solve login", model: "fast", effort: "high"},
		},
	} {
		t.Run(tc.id+tc.args, func(t *testing.T) {
			host := &fakeHost{}
			result, err := findTool(t, host, tc.id).Execute(t.Context(), json.RawMessage(tc.args))
			require.NoError(t, err)
			assert.Equal(t, tc.title, result.Title)
			assert.Equal(t, tc.output, result.Output)
			assert.Equal(t, []hostCall{tc.call}, host.calls)
			host.err = errors.New("owner-specific refusal")
			_, err = findTool(t, host, tc.id).Execute(t.Context(), json.RawMessage(tc.args))
			require.ErrorIs(t, err, host.err)
			assert.EqualError(t, err, "owner-specific refusal")
		})
	}
}

func TestSpawnToolOffersNoWorktree(t *testing.T) {
	t.Parallel()
	spawn := findTool(t, &fakeHost{}, orchestrator.IDSpawnSession)
	assert.NotContains(t, string(spawn.Parameters()), "worktree")
	assert.NotContains(t, spawn.Description(), "worktree")
}

func TestSpawnSessionOffersOptionalModel(t *testing.T) {
	t.Parallel()
	var schema struct {
		Properties map[string]struct {
			Type string `json:"type"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	require.NoError(t, json.Unmarshal(findTool(t, &fakeHost{}, orchestrator.IDSpawnSession).Parameters(), &schema))
	require.Contains(t, schema.Properties, "model")
	assert.Equal(t, "string", schema.Properties["model"].Type)
	assert.Equal(t, []string{"project", "prompt"}, schema.Required)
}

func TestSpawnSessionOffersOptionalEffort(t *testing.T) {
	t.Parallel()
	var schema struct {
		Properties map[string]struct {
			Type        string `json:"type"`
			Description string `json:"description"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	require.NoError(t, json.Unmarshal(findTool(t, &fakeHost{}, orchestrator.IDSpawnSession).Parameters(), &schema))
	require.Contains(t, schema.Properties, "effort")
	assert.Equal(t, "string", schema.Properties["effort"].Type)
	assert.Contains(t, schema.Properties["effort"].Description, "Set only when the user explicitly names a level")
	assert.Equal(t, []string{"project", "prompt"}, schema.Required)
}

func TestToolsDeclarations(t *testing.T) {
	tools := NewOrchestratorTools(nil, 12)
	require.Len(t, tools, 8)
	for _, id := range []string{orchestrator.IDSpawnSession, orchestrator.IDKillSession} {
		description := findTool(t, &fakeHost{}, id).Description()
		assert.Contains(t, description, "the list of runs")
		assert.NotContains(t, description, "/sessions")
	}
	for i, tc := range []struct{ id, trail, prompt string }{
		{orchestrator.IDListSessions, "filter", "list your root sessions"},
		{orchestrator.IDSendToSession, "message", "write to a session"},
		{orchestrator.IDSpawnSession, "prompt", "start a session in a project"},
		{id: orchestrator.IDReadSession, trail: "", prompt: "read a session's chat"},
		{id: orchestrator.IDSubscribe, prompt: "get a signal when a session's turn ends"},
		{id: orchestrator.IDUnsubscribe, prompt: "stop those signals"},
		{id: orchestrator.IDStopSession, prompt: "stop a session you spawned"},
		{id: orchestrator.IDKillSession, prompt: "kill a session you spawned"},
	} {
		candidate := tools[i]
		assert.Equal(t, tc.id, candidate.ID())
		assert.False(t, candidate.ParallelSafe())
		arguments, err := json.Marshal(map[string]string{tc.trail: tc.trail})
		require.NoError(t, err)
		assert.Equal(t, tc.trail, tool.TrailLine(llmwire.ToolCall{
			Name: candidate.ID(), Arguments: arguments,
		}, "", func(value string) string { return value }).Argument)
		prompt, ok := candidate.(tool.PromptDeclarer)
		require.True(t, ok)
		assert.Equal(
			t,
			tool.PromptDeclaration{Group: tool.PromptGroupSessions, Order: i + 1, Description: tc.prompt},
			prompt.PromptDeclaration(),
		)
		assert.NotEmpty(t, candidate.Description())
		var schema map[string]any
		require.NoError(t, json.Unmarshal(candidate.Parameters(), &schema))
		assert.Equal(t, "object", schema["type"])
	}
}

func TestRenderSessions(t *testing.T) {
	now := time.Date(2026, time.November, 17, 12, 0, 0, 0, time.UTC)
	entries := []orchestrator.Entry{
		{
			ID:       12,
			Name:     "coagent · fix flaky tests",
			State:    "idle",
			Activity: now.Add(-5*time.Minute - 59*time.Second),
			Self:     true,
		},
		{ID: 13, Name: "api", State: "running", Activity: now.Add(-90 * time.Minute)},
		{ID: 14, Name: "docs", State: "stopped", Activity: now.Add(-49 * time.Hour)},
		{ID: 15, Name: "future", State: "parked", Activity: now.Add(time.Minute)},
	}
	assert.Equal(t, "#12 coagent · fix flaky tests — idle, active 5m ago (this session)\n"+
		"#13 api — running, active 1h ago\n#14 docs — stopped, active 2d ago\n#15 future — parked, active 0m ago",
		renderSessions(entries, 4, "", now))
	assert.Equal(t, "No sessions.", renderSessions(nil, 0, "", now))
	assert.Equal(t, `No sessions match "unknown".`, renderSessions(nil, 0, "unknown", now))
	many := make([]orchestrator.Entry, 20)
	for i := range many {
		many[i] = entries[i%len(entries)]
	}
	listed := renderSessions(many, 21, "", now)
	assert.Equal(t, renderSessions(many, 20, "", now)+"\n… and 1 more; narrow with filter", listed)
	assert.Equal(t, 20, strings.Count(listed, "\n"))
}

func findTool(t *testing.T, host orchestrator.Host, id string) tool.Tool {
	t.Helper()
	for _, candidate := range NewOrchestratorTools(host, 12) {
		if candidate.ID() == id {
			return candidate
		}
	}
	t.Fatalf("tool %s is missing", id)
	return nil
}
