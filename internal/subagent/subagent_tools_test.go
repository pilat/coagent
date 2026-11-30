package subagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetSubagentResultTool_NilSpawner(t *testing.T) {
	tt := NewGetSubagentResultTool(nil, 7)

	_, err := tt.Execute(context.Background(), json.RawMessage(`{"id":1}`))
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("expected not-available error, got %v", err)
	}
}

func TestGetSubagentResultTool_Validation(t *testing.T) {
	tt := NewGetSubagentResultTool(&mockSpawner{}, 7)

	if _, err := tt.Execute(context.Background(), json.RawMessage(`{"id":0}`)); err == nil {
		t.Fatal("expected error for id=0")
	}

	if _, err := tt.Execute(context.Background(), json.RawMessage(`{`)); err == nil {
		t.Fatal("expected error for malformed json")
	}
}

func TestFormatChildResult(t *testing.T) {
	tests := []struct {
		name string
		res  ChildResult
		want []string
	}{
		{
			name: "completed with text",
			res:  ChildResult{ChildID: 7, Outcome: "completed", Iteration: 3, Output: "done: 42"},
			want: []string{"#7", "completed", "3 iterations", "done: 42"},
		},
		{
			name: "incomplete carries the context note",
			res: ChildResult{
				ChildID:   7,
				Outcome:   "incomplete",
				Iteration: 12,
				Output:    "ended without a final answer after 12 iterations",
			},
			want: []string{"incomplete", "without a final answer"},
		},
		{
			name: "legacy empty outcome falls back to a neutral label",
			res:  ChildResult{ChildID: 7, Outcome: "", Iteration: 2, Output: "some text"},
			want: []string{"finished", "some text"},
		},
		{
			name: "empty output falls back to a placeholder, never blank",
			res:  ChildResult{ChildID: 7, Outcome: "error", Iteration: 0, Output: ""},
			want: []string{"error", "(no output)"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatChildResult(tc.res)
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("formatChildResult = %q, missing %q", got, w)
				}
			}
		})
	}
}

func TestGetSubagentResultTool_TerminalAndRunning(t *testing.T) {
	tests := []struct {
		name        string
		res         ChildResult
		wantInTitle string
		wantInOut   string
	}{
		{
			name: "terminal completed includes output",
			res: ChildResult{
				ChildID:   42,
				State:     "completed",
				Terminal:  true,
				Iteration: 3,
				Output:    "the answer",
			},
			wantInTitle: "completed",
			wantInOut:   "the answer",
		},
		{
			name:        "running has no result yet",
			res:         ChildResult{ChildID: 42, State: "running", Terminal: false, Iteration: 1},
			wantInTitle: "running",
			wantInOut:   "No result yet",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sp := &mockSpawner{resultFn: func(_ context.Context, _ int64) (ChildResult, error) {
				return tc.res, nil
			}}
			tt := NewGetSubagentResultTool(sp, 7)

			out, err := tt.Execute(context.Background(), json.RawMessage(`{"id":42}`))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !strings.Contains(out.Title, tc.wantInTitle) {
				t.Errorf("title %q missing %q", out.Title, tc.wantInTitle)
			}

			if !strings.Contains(out.Output, tc.wantInOut) {
				t.Errorf("output %q missing %q", out.Output, tc.wantInOut)
			}

			if out.Metadata["terminal"] != tc.res.Terminal {
				t.Errorf("terminal metadata = %v, want %v", out.Metadata["terminal"], tc.res.Terminal)
			}
		})
	}
}

func TestGetSubagentResultTool_SpawnerError(t *testing.T) {
	sp := &mockSpawner{resultFn: func(_ context.Context, _ int64) (ChildResult, error) {
		return ChildResult{}, errors.New("boom")
	}}
	tt := NewGetSubagentResultTool(sp, 7)

	if _, err := tt.Execute(context.Background(), json.RawMessage(`{"id":7}`)); err == nil {
		t.Fatal("expected spawner error to propagate")
	}
}

func TestSendToSubagentTool_NilSpawner(t *testing.T) {
	tt := NewSendToSubagentTool(nil, 7)

	_, err := tt.Execute(context.Background(), json.RawMessage(`{"id":1,"message":"go"}`))
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("expected not-available error, got %v", err)
	}
}

func TestSendToSubagentTool_Validation(t *testing.T) {
	tt := NewSendToSubagentTool(&mockSpawner{}, 7)

	if _, err := tt.Execute(context.Background(), json.RawMessage(`{"id":0,"message":"go"}`)); err == nil {
		t.Fatal("expected error for id=0")
	}

	if _, err := tt.Execute(context.Background(), json.RawMessage(`{"id":1,"message":""}`)); err == nil {
		t.Fatal("expected error for empty message")
	}
}

func TestSendToSubagentTool_Delivers(t *testing.T) {
	sp := &mockSpawner{}
	tt := NewSendToSubagentTool(sp, 7)

	out, err := tt.Execute(context.Background(), json.RawMessage(`{"id":9,"message":"more work"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if sp.lastSentID != 9 || sp.lastSentMsg != "more work" {
		t.Errorf("forwarded (%d,%q), want (9,\"more work\")", sp.lastSentID, sp.lastSentMsg)
	}

	if out.Metadata["id"] != int64(9) {
		t.Errorf("id metadata = %v, want 9", out.Metadata["id"])
	}
}

func TestSendToSubagentTool_SpawnerError(t *testing.T) {
	sp := &mockSpawner{sendFn: func(_ context.Context, _ int64, _ string) error {
		return errors.New("boom")
	}}
	tt := NewSendToSubagentTool(sp, 7)

	if _, err := tt.Execute(context.Background(), json.RawMessage(`{"id":3,"message":"x"}`)); err == nil {
		t.Fatal("expected spawner error to propagate")
	}
}

func TestSubagentFollowUpTools_BindTheCallingSession(t *testing.T) {
	t.Parallel()
	refused := errors.New("subagent 42 not found")
	sp := &mockSpawner{
		resultFn: func(context.Context, int64) (ChildResult, error) { return ChildResult{}, refused },
		sendFn:   func(context.Context, int64, string) error { return refused },
	}
	_, err := NewSendToSubagentTool(sp, 7).Execute(t.Context(), json.RawMessage(`{"id":42,"message":"go"}`))
	require.EqualError(t, err, "send to subagent: subagent 42 not found")
	_, err = NewGetSubagentResultTool(sp, 7).Execute(t.Context(), json.RawMessage(`{"id":42}`))
	require.EqualError(t, err, "get subagent result: subagent 42 not found")
	assert.Equal(t, [2]int64{7, 42}, [2]int64{sp.lastSentCaller, sp.lastSentID})
	assert.Equal(t, [2]int64{7, 42}, [2]int64{sp.lastResultCaller, sp.lastResultID})
}

func TestSendToSubagentTool_NamesTheParentOfADeeperDescendant(t *testing.T) {
	t.Parallel()
	out, err := NewSendToSubagentTool(&mockSpawner{sendParent: 9}, 7).
		Execute(t.Context(), json.RawMessage(`{"id":42,"message":"go"}`))
	require.NoError(t, err)
	assert.Equal(
		t,
		"Message queued for subagent #42. Its result goes to its parent #9, not to you; #9 reports to you as usual.",
		out.Output,
	)
	assert.Equal(t, "sent to subagent #42", out.Title)
}

func TestStopSubagentTool_NilSpawner(t *testing.T) {
	t.Parallel()
	_, err := NewStopSubagentTool(nil, 7).Execute(t.Context(), json.RawMessage(`{"id":42}`))
	require.EqualError(t, err, "subagents are not available in this context")
}

func TestStopSubagentTool_Validation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		params string
		want   string
	}{
		{name: "bad json", params: `{`, want: "invalid parameters:"},
		{name: "zero id", params: `{"id":0}`, want: "id is required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sp := &mockSpawner{}
			_, err := NewStopSubagentTool(sp, 7).Execute(t.Context(), json.RawMessage(tc.params))
			require.ErrorContains(t, err, tc.want)
			assert.Zero(t, sp.lastStopParent)
		})
	}
}

func TestStopSubagentTool_PassesParentAndChild(t *testing.T) {
	t.Parallel()
	sp := &mockSpawner{}
	tl := NewStopSubagentTool(sp, 7)
	assert.Equal(t, "stop_subagent", tl.ID())
	assert.False(t, tl.ParallelSafe())
	assert.True(t, json.Valid(tl.Parameters()))
	_, err := tl.Execute(t.Context(), json.RawMessage(`{"id":42}`))
	require.NoError(t, err)
	assert.Equal(t, int64(7), sp.lastStopParent)
	assert.Equal(t, int64(42), sp.lastStopID)
}

func TestStopSubagentTool_RendersOutcomes(t *testing.T) {
	for _, tc := range []struct {
		state   State
		changed bool
	}{
		{state: StateRunning, changed: true},
		{state: StateCompleted},
		{state: StateError},
		{state: StateStopped},
		{state: StateKilled},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			t.Parallel()
			sp := &mockSpawner{stopFn: func(_ context.Context, _, id int64) (Stopped, error) {
				return Stopped{ChildID: id, State: tc.state, Changed: tc.changed}, nil
			}}
			out, err := NewStopSubagentTool(sp, 7).Execute(t.Context(), json.RawMessage(`{"id":42}`))
			require.NoError(t, err)
			want := fmt.Sprintf("Subagent #42 is %s; nothing to stop.", tc.state)
			if tc.changed {
				want = "Stopped subagent #42: whatever it was running — model and tool calls, its own subagents, its background processes and queued work — was cancelled. It keeps its history: send_to_subagent starts a new round on it. No result will arrive for the stopped round."
			}
			assert.Equal(t, want, out.Output)
			assert.Equal(t, "stop subagent #42", out.Title)
			assert.Equal(t, map[string]any{"id": int64(42), "state": tc.state, "changed": tc.changed}, out.Metadata)
		})
	}
}

func TestStopSubagentTool_SpawnerError(t *testing.T) {
	t.Parallel()
	cause := errors.New("stop failed")
	sp := &mockSpawner{stopFn: func(context.Context, int64, int64) (Stopped, error) {
		return Stopped{}, cause
	}}
	_, err := NewStopSubagentTool(sp, 7).Execute(t.Context(), json.RawMessage(`{"id":42}`))
	require.EqualError(t, err, "stop subagent: stop failed")
	require.ErrorIs(t, err, cause)
}

func TestGetSubagentResultTool_StoppedSaysNoResultArrives(t *testing.T) {
	t.Parallel()
	sp := &mockSpawner{resultFn: func(_ context.Context, id int64) (ChildResult, error) {
		return ChildResult{ChildID: id, State: StateStopped, Iteration: 3}, nil
	}}
	out, err := NewGetSubagentResultTool(sp, 7).Execute(t.Context(), json.RawMessage(`{"id":42}`))
	require.NoError(t, err)
	assert.Equal(
		t,
		"Subagent #42 is stopped (3 iterations). No result will arrive for its stopped round; send_to_subagent starts a new round on its history.",
		out.Output,
	)
	assert.NotContains(t, out.Output, "will arrive automatically")
	assert.Equal(t, "subagent #42: stopped", out.Title)
	assert.Equal(t, map[string]any{
		"id": int64(42), "state": StateStopped, "outcome": Outcome(""), "terminal": false, "iteration": 3,
	}, out.Metadata)
}
