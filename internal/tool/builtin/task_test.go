package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

// mockSpawner implements the daemon spawner interface for task-tool tests.
type mockSpawner struct {
	lastReq          sessionwire.SubagentSpawn
	spawnCount       int
	spawnFn          func(ctx context.Context, req sessionwire.SubagentSpawn) (sessionwire.SubagentResult, error)
	linkPendingFn    func(ctx context.Context, parentID int64, taskCallID string) (bool, error)
	resultFn         func(ctx context.Context, childID int64) (sessionwire.SubagentResult, error)
	lastResultCaller int64
	lastResultID     int64
	sendFn           func(ctx context.Context, childID int64, msg string) error
	sendParent       int64 // 0: the target is the caller's own child
	lastSentCaller   int64
	lastSentID       int64
	lastSentMsg      string
	stopFn           func(ctx context.Context, parentID, childID int64) (sessionwire.SubagentStop, error)
	lastStopParent   int64
	lastStopID       int64
}

func (m *mockSpawner) Spawn(ctx context.Context, req sessionwire.SubagentSpawn) (sessionwire.SubagentResult, error) {
	m.lastReq = req
	m.spawnCount++

	if m.spawnFn != nil {
		return m.spawnFn(ctx, req)
	}

	return sessionwire.SubagentResult{ChildID: 123, State: "spawned"}, nil
}

func (m *mockSpawner) Result(ctx context.Context, callerID, childID int64) (sessionwire.SubagentResult, error) {
	m.lastResultCaller = callerID
	m.lastResultID = childID

	if m.resultFn != nil {
		return m.resultFn(ctx, childID)
	}

	return sessionwire.SubagentResult{ChildID: childID, State: "completed", Terminal: true}, nil
}

func (m *mockSpawner) SendToChild(ctx context.Context, callerID, childID int64, _ string, msg string) (int64, error) {
	m.lastSentCaller = callerID
	m.lastSentID = childID
	m.lastSentMsg = msg

	parentID := callerID
	if m.sendParent != 0 {
		parentID = m.sendParent
	}

	if m.sendFn != nil {
		return parentID, m.sendFn(ctx, childID, msg)
	}

	return parentID, nil
}

func (m *mockSpawner) LinkPending(ctx context.Context, parentID int64, taskCallID string) (bool, error) {
	if m.linkPendingFn != nil {
		return m.linkPendingFn(ctx, parentID, taskCallID)
	}

	return false, nil
}

func (m *mockSpawner) StopChild(ctx context.Context, parentID, childID int64) (sessionwire.SubagentStop, error) {
	m.lastStopParent = parentID
	m.lastStopID = childID
	if m.stopFn != nil {
		return m.stopFn(ctx, parentID, childID)
	}

	return sessionwire.SubagentStop{ChildID: childID, State: sessionwire.SubagentStateRunning, Changed: true}, nil
}

func newTestTaskTool(
	spawner Spawner,
	parentID int64,
	catalog *loader.Service,
	candidates []config.ModelEntry,
	browser registry.BrowserSettings,
	browserAvailable bool,
) tool.Tool {
	var types []registry.AgentTypeConfig
	var skills loader.SkillCatalog
	if catalog != nil {
		skills = catalog
		for _, agent := range catalog.ListSubagents() {
			types = append(types, registry.AgentTypeConfig{
				Name:        registry.AgentType(agent.Name),
				Description: agent.Description,
				Mode:        registry.ModeSubagent,
				Model:       agent.Model,
			})
		}
	}

	return NewTaskTool(spawner, parentID, registry.NewSet(types, browser), skills, candidates, browserAvailable)
}

func taskToolWith(sp *mockSpawner) tool.Tool {
	return newTestTaskTool(sp, 7, nil, nil, registry.BrowserSettings{}, false)
}

func taskToolWithSkills(sp *mockSpawner, skills ...*loader.Skill) tool.Tool {
	catalog := loader.New()
	for _, skill := range skills {
		catalog.RegisterSkill(skill)
	}

	return newTestTaskTool(sp, 7, catalog, nil, registry.BrowserSettings{}, false)
}

func TestTaskToolBrowserAvailability(t *testing.T) {
	task := newTestTaskTool(&mockSpawner{}, 7, loader.New(), nil, registry.BrowserSettings{}, false).(*taskTool)
	params := TaskParams{Prompt: "inspect", Description: "browse", SubagentType: string(registry.AgentTypeBrowser)}
	assert.NotContains(t, string(task.Parameters()), `"browser"`)
	assert.NotContains(t, task.Description(), "browser")
	require.Error(t, task.validateParams(params))
	task = newTestTaskTool(&mockSpawner{}, 7, loader.New(), nil, registry.BrowserSettings{}, true).(*taskTool)
	assert.Contains(t, string(task.Parameters()), `"browser"`)
	assert.Contains(t, task.Description(), "- browser:")
	assert.Contains(t, task.Description(), "at most one browser subagent")
	assert.Contains(t, task.Description(), "launch a new browser task")
	assert.Contains(t, task.Description(), "previous result's findings")
	assert.Contains(t, task.Description(), "unfinished multi-step flow")
	assert.NotContains(t, task.Description(), "general, browser, or custom")
	assert.NoError(t, task.validateParams(params))
}

func TestTaskToolReservedSubagentDoesNotShadowBrowser(t *testing.T) {
	t.Parallel()

	set := registry.NewSet([]registry.AgentTypeConfig{
		{Name: registry.AgentTypeBrowser, Description: "shadow", Mode: registry.ModeSubagent},
	}, registry.BrowserSettings{})
	task := NewTaskTool(&mockSpawner{}, 7, set, nil, nil, true).(*taskTool)
	browser, ok := registry.NewSet(nil, registry.BrowserSettings{}).Get(registry.AgentTypeBrowser)
	require.True(t, ok)

	description := task.Description()
	assert.Equal(t, 1, strings.Count(description, "- browser:"))
	assert.Contains(t, description, "- browser: "+browser.Description)
	assert.NotContains(t, description, "shadow")
}

func TestTaskTool_NilLoaderReturnsUnavailable(t *testing.T) {
	t.Parallel()

	for _, background := range []bool{false, true} {
		t.Run(fmt.Sprintf("background_%t", background), func(t *testing.T) {
			t.Parallel()

			sp := &mockSpawner{}
			task := newTestTaskTool(sp, 7, nil, nil, registry.BrowserSettings{}, false)
			params, err := json.Marshal(TaskParams{
				Skill: "review", Description: "review task", SubagentType: "general", Background: background,
			})
			require.NoError(t, err)

			var result *tool.Result
			require.NotPanics(t, func() {
				result, err = task.Execute(tool.WithCallID(t.Context(), "nil-loader"), params)
			})
			require.Nil(t, result)
			require.EqualError(t, err, "resolve task skill: skill catalog is unavailable")
			assert.Zero(t, sp.spawnCount)
		})
	}
}

func TestTaskTool_SkillSeedsForegroundAndBackground(t *testing.T) {
	for _, background := range []bool{false, true} {
		t.Run(fmt.Sprintf("background_%t", background), func(t *testing.T) {
			sp := &mockSpawner{}
			task := taskToolWithSkills(sp, &loader.Skill{
				Name: "pilat:review", Description: "Review changes", Content: "Inspect $ARGUMENTS.",
			})
			params, err := json.Marshal(TaskParams{
				Skill: " review ", SkillArgs: "the diff", Description: "review task",
				SubagentType: "general", Background: background,
			})
			require.NoError(t, err)

			_, err = task.Execute(tool.WithCallID(context.Background(), "skill-call"), params)
			if background {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tool.ErrSuspend)
			}
			assert.Contains(t, sp.lastReq.Prompt, "<name>pilat:review</name>")
			assert.Contains(t, sp.lastReq.Prompt, "Inspect the diff.")
			assert.Equal(t, 1, sp.spawnCount)
		})
	}
}

func TestTaskTool_SkillFailuresDoNotSpawn(t *testing.T) {
	tests := []TaskParams{
		{Description: "task", SubagentType: "general"},
		{Prompt: "prompt", Skill: "review", Description: "task", SubagentType: "general"},
		{SkillArgs: "args", Description: "task", SubagentType: "general"},
		{Skill: "missing", Description: "task", SubagentType: "general"},
	}
	for _, params := range tests {
		sp := &mockSpawner{}
		task := taskToolWithSkills(sp, &loader.Skill{Name: "review", Content: "Review."})
		encoded, err := json.Marshal(params)
		require.NoError(t, err)
		_, err = task.Execute(tool.WithCallID(context.Background(), "skill-failure"), encoded)
		require.Error(t, err)
		assert.Zero(t, sp.spawnCount)
	}
}

func TestTaskTool_BlockingReplayDoesNotResolveSkillAgain(t *testing.T) {
	sp := &mockSpawner{linkPendingFn: func(context.Context, int64, string) (bool, error) {
		return true, nil
	}}
	task := newTestTaskTool(sp, 7, nil, nil, registry.BrowserSettings{}, false)
	params, err := json.Marshal(TaskParams{
		Skill: "removed-skill", Description: "task", SubagentType: "general",
	})
	require.NoError(t, err)

	_, err = task.Execute(tool.WithCallID(context.Background(), "replayed-call"), params)
	require.ErrorIs(t, err, tool.ErrSuspend)
	assert.Zero(t, sp.spawnCount)
}

func TestTaskTool_BackgroundSpawns(t *testing.T) {
	sp := &mockSpawner{}
	tt := taskToolWith(sp)

	params, _ := json.Marshal(TaskParams{
		Prompt:       "do something",
		Description:  "bg task",
		SubagentType: "general",
		Background:   true,
	})

	ctx := tool.WithCallID(context.Background(), "call-bg")

	result, err := tt.Execute(ctx, params)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if sp.lastReq.Blocking {
		t.Error("background task must spawn with Blocking=false")
	}

	if sp.lastReq.TaskCallID != "call-bg" {
		t.Errorf("expected TaskCallID call-bg, got %q", sp.lastReq.TaskCallID)
	}

	if sp.lastReq.ParentID != 7 {
		t.Errorf("parent id not propagated: %+v", sp.lastReq)
	}

	if !strings.Contains(result.Output, "subagent_id: 123") {
		t.Errorf("output missing child id metadata: %s", result.Output)
	}

	if !strings.Contains(result.Output, "result will arrive automatically in a new turn") {
		t.Errorf("output must explain automatic wake-up: %s", result.Output)
	}
	if !strings.Contains(result.Output, "end the response") {
		t.Errorf("output must repeat the no-poll canary contract: %s", result.Output)
	}

	if strings.Contains(result.Output, "Poll its progress") {
		t.Errorf("output must not encourage polling: %s", result.Output)
	}
}

func TestSubagentToolDescriptionsTeachExecutionContract(t *testing.T) {
	task := taskToolWith(&mockSpawner{})
	taskDescription := task.Description()
	taskParameters := string(task.Parameters())
	var schema map[string]any
	require.NoError(t, json.Unmarshal(task.Parameters(), &schema))
	assert.Equal(t, "object", schema["type"])
	assert.NotContains(t, schema, "oneOf")
	assert.NotContains(t, schema, "anyOf")
	assert.Equal(t, []any{"description", "subagent_type"}, schema["required"])
	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	for _, name := range []string{"prompt", "skill", "skill_args", "description", "subagent_type", "model", "effort", "background"} {
		assert.Contains(t, properties, name)
	}

	if strings.Contains(taskParameters, `"id"`) {
		t.Errorf("task must not advertise the removed fake resume path: %s", taskParameters)
	}

	for _, want := range []string{
		"Set effort only when the user explicitly names a reasoning level; otherwise omit it to inherit",
		"Bounded research whose raw searches and file reads would add noise to the parent context",
		"Keep dependent work sequential",
		"does not receive the parent conversation",
		"the same context files (global, project, and local) and curated memories as you",
		"one self-contained answer with file:line evidence and material gaps",
		"do not duplicate the subagent's work",
		"Do not routinely resume explore or ask it to confirm its answer",
		"general or custom subagent's assignment",
		"numeric subagent_id shown in the task result",
		"Foreground (background omitted or false): use when you need the answer before continuing",
		"Background (background=true): use only when you can continue useful independent work",
		"receive the result automatically in a later turn",
		"Never use sleep, schedule, or repeated get_subagent_result calls to wait for subagents",
		"Provide exactly one opening input",
		"Never send prompt and skill together",
		"optional skill_args replace its $ARGUMENTS placeholder",
	} {
		if !strings.Contains(taskDescription, want) {
			t.Errorf("task description missing %q:\n%s", want, taskDescription)
		}
	}

	for _, forbidden := range []string{"3 or fewer total tool calls", "ALWAYS launch independent tasks", "ZERO context"} {
		if strings.Contains(taskDescription, forbidden) {
			t.Errorf("task description retains brittle guidance %q:\n%s", forbidden, taskDescription)
		}
	}

	if strings.Contains(taskParameters, "poll with get_subagent_result") {
		t.Errorf("background parameter must not encourage polling: %s", taskParameters)
	}

	for _, want := range []string{
		"Set true only when you can continue useful independent work without the answer",
		"parent receives the result automatically in a later turn",
		"Never use sleep or get_subagent_result polling to wait for it",
		"Use exactly one of prompt or skill",
		"only valid when skill is set",
	} {
		if !strings.Contains(taskParameters, want) {
			t.Errorf("background parameter missing %q: %s", want, taskParameters)
		}
	}

	resultTool := NewGetSubagentResultTool(&mockSpawner{}, 7)
	resultDescription := resultTool.Description()
	for _, want := range []string{
		"one-off diagnostic snapshot",
		"deliberate inspection and troubleshooting",
		"parent receives the result automatically in a later turn",
		"end the response",
	} {
		if !strings.Contains(resultDescription, want) {
			t.Errorf("get_subagent_result description missing %q:\n%s", want, resultDescription)
		}
	}

	for _, forbidden := range []string{"check again later", "polling is optional"} {
		if strings.Contains(resultDescription, forbidden) {
			t.Errorf("get_subagent_result description encourages polling with %q: %s", forbidden, resultDescription)
		}
	}

	sendTool := NewSendToSubagentTool(&mockSpawner{}, 7)
	sendDescription := sendTool.Description()
	for _, want := range []string{
		"same subagent session previously launched with task, whether it was foreground or background",
		"preserving that session's full context",
		"For browser follow-ups, start a new task with the previous findings",
		"not a status check",
		"result arrives automatically in a later turn",
		"Do not use sleep or schedule to poll",
		"end the response",
	} {
		if !strings.Contains(sendDescription, want) {
			t.Errorf("send_to_subagent description missing %q:\n%s", want, sendDescription)
		}
	}
}

func TestGetSubagentResult_RunningOutputIsDiagnosticNotPollingPrompt(t *testing.T) {
	sp := &mockSpawner{
		resultFn: func(_ context.Context, childID int64) (sessionwire.SubagentResult, error) {
			return sessionwire.SubagentResult{ChildID: childID, State: "running", Iteration: 2}, nil
		},
	}
	result, err := NewGetSubagentResultTool(sp, 7).Execute(context.Background(), []byte(`{"id":123}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if !strings.Contains(result.Output, "diagnostic snapshot") ||
		!strings.Contains(result.Output, "result will arrive automatically in a new turn") {
		t.Errorf("running output must explain snapshot and automatic wake-up: %s", result.Output)
	}
	if !strings.Contains(result.Output, "end the response") {
		t.Errorf("running output must repeat the no-poll canary contract: %s", result.Output)
	}
	if strings.Contains(result.Output, "check again") {
		t.Errorf("running output must not encourage polling: %s", result.Output)
	}
}

func TestSendToSubagent_OutputConfirmsDurableAcceptance(t *testing.T) {
	result, err := NewSendToSubagentTool(&mockSpawner{}, 7).Execute(
		context.Background(),
		[]byte(`{"id":123,"message":"do more"}`),
	)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if !strings.Contains(result.Output, "Follow-up durably accepted for subagent session #123") ||
		!strings.Contains(result.Output, "next result will arrive automatically in a new turn") {
		t.Errorf("send output must confirm durable acceptance and automatic wake-up: %s", result.Output)
	}
	if !strings.Contains(result.Output, "end the response") {
		t.Errorf("send output must repeat the no-poll canary contract: %s", result.Output)
	}
}

func TestTaskTool_BlockingSuspends(t *testing.T) {
	sp := &mockSpawner{}
	tt := taskToolWith(sp)

	params, _ := json.Marshal(TaskParams{
		Prompt:       "do something",
		Description:  "blocking task",
		SubagentType: "general",
	})

	ctx := tool.WithCallID(context.Background(), "call-block")

	_, err := tt.Execute(ctx, params)
	if !errors.Is(err, tool.ErrSuspend) {
		t.Fatalf("blocking task must suspend, got err=%v", err)
	}

	if !sp.lastReq.Blocking {
		t.Error("blocking task must spawn with Blocking=true")
	}

	if sp.spawnCount != 1 {
		t.Errorf("expected exactly one spawn, got %d", sp.spawnCount)
	}
}

func TestTaskTool_BlockingResumeIsIdempotent(t *testing.T) {
	sp := &mockSpawner{
		linkPendingFn: func(_ context.Context, parentID int64, taskCallID string) (bool, error) {
			if parentID != 7 || taskCallID != "call-resume" {
				t.Errorf("unexpected LinkPending args: parent=%d call=%q", parentID, taskCallID)
			}

			return true, nil // child still in flight
		},
	}
	tt := taskToolWith(sp)

	params, _ := json.Marshal(TaskParams{
		Prompt:       "do something",
		Description:  "blocking task",
		SubagentType: "general",
	})

	ctx := tool.WithCallID(context.Background(), "call-resume")

	_, err := tt.Execute(ctx, params)
	if !errors.Is(err, tool.ErrSuspend) {
		t.Fatalf("resume of live link must re-suspend, got err=%v", err)
	}

	if sp.spawnCount != 0 {
		t.Errorf("resume of a live link must NOT re-fork, spawnCount=%d", sp.spawnCount)
	}
}

func TestTaskTool_ResolvesAgentTypeModel(t *testing.T) {
	sp := &mockSpawner{}
	catalog := loader.New()
	catalog.RegisterSubagent(&loader.Subagent{Name: "reviewer", Model: "agent-model"})
	tt := newTestTaskTool(sp, 7, catalog, nil, registry.BrowserSettings{}, false)

	params, _ := json.Marshal(TaskParams{
		Prompt:       "review it",
		Description:  "bg task",
		SubagentType: "reviewer",
		Background:   true,
	})

	if _, err := tt.Execute(tool.WithCallID(context.Background(), "call-model"), params); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if sp.lastReq.AgentModel != "agent-model" {
		t.Errorf("AgentModel = %q, want agent-model", sp.lastReq.AgentModel)
	}
}

func TestTaskTool_RequiresCallIdentity(t *testing.T) {
	for _, background := range []bool{false, true} {
		sp := &mockSpawner{}
		tt := taskToolWith(sp)
		params, _ := json.Marshal(TaskParams{
			Prompt:       "do something",
			Description:  "task",
			SubagentType: "general",
			Background:   background,
		})

		_, err := tt.Execute(context.Background(), params)
		if err == nil || !strings.Contains(err.Error(), "tool call id") {
			t.Fatalf("background=%t: expected tool call identity error, got %v", background, err)
		}
		if sp.spawnCount != 0 {
			t.Fatalf("background=%t: unidentifiable task must not spawn", background)
		}
	}
}

func TestTaskTool_RejectsUnknownSubagentType(t *testing.T) {
	tt := taskToolWith(&mockSpawner{})

	params, _ := json.Marshal(TaskParams{
		Prompt:       "do it",
		Description:  "task",
		SubagentType: "does-not-exist",
	})

	if _, err := tt.Execute(context.Background(), params); err == nil {
		t.Fatal("expected error for unknown subagent type")
	}
}

func TestTaskTool_NoSpawnerErrors(t *testing.T) {
	tt := newTestTaskTool(nil, 0, nil, nil, registry.BrowserSettings{}, false)

	params, _ := json.Marshal(TaskParams{
		Prompt:       "do something",
		Description:  "task",
		SubagentType: "general",
	})

	if _, err := tt.Execute(context.Background(), params); err == nil {
		t.Fatal("expected error when no spawner is wired")
	}
}

func TestTaskTool_MetadataFormat(t *testing.T) {
	id := int64(789)
	got := taskMetadata(id)
	expected := "\n\n<task_metadata>\nsubagent_id: 789\n</task_metadata>"

	if got != expected {
		t.Errorf("taskMetadata() = %q, want %q", got, expected)
	}
}

func TestTaskTool_OnlyTaggedModelsAreExplicitCandidates(t *testing.T) {
	sp := &mockSpawner{}
	tt := newTestTaskTool(sp, 7, nil, []config.ModelEntry{
		{ID: "tagged", Name: "Candidate", Tags: []string{"coding", "fast"}},
	}, registry.BrowserSettings{}, false)

	assert.Contains(t, tt.Description(), "inherit (default)")
	assert.Contains(t, tt.Description(), "tagged: Candidate (tags: coding, fast)")
	assert.NotContains(t, tt.Description(), "untagged")

	ctx := tool.WithCallID(context.Background(), "candidate-call")
	valid, _ := json.Marshal(
		TaskParams{Prompt: "do", Description: "do", SubagentType: "general", Model: "tagged", Background: true},
	)
	_, err := tt.Execute(ctx, valid)
	require.NoError(t, err)
	assert.Equal(t, 1, sp.spawnCount)

	invalid, _ := json.Marshal(
		TaskParams{Prompt: "do", Description: "do", SubagentType: "general", Model: "untagged", Background: true},
	)
	_, err = tt.Execute(ctx, invalid)
	require.Error(t, err)
	assert.Equal(t, 1, sp.spawnCount)
}

func TestTaskTool_AdvertisesInheritanceWithoutTaggedModels(t *testing.T) {
	tt := newTestTaskTool(&mockSpawner{}, 7, nil, nil, registry.BrowserSettings{}, false)

	assert.Contains(t, tt.Description(), "inherit (default): use the current session model")
	assert.NotContains(t, tt.Description(), "untagged")
}

func TestTaskToolPinnedBrowserIgnoresModelParameter(t *testing.T) {
	t.Parallel()

	for _, background := range []bool{false, true} {
		t.Run(fmt.Sprintf("background_%t", background), func(t *testing.T) {
			t.Parallel()

			sp := &mockSpawner{}
			task := newTestTaskTool(sp, 7, nil, []config.ModelEntry{{ID: "tagged", Tags: []string{"fast"}}},
				registry.BrowserSettings{Model: "cheap", Effort: "low", Tools: []string{"write", "read"}}, true).(*taskTool)
			params, err := json.Marshal(TaskParams{
				Prompt: "browse", Description: "browse", SubagentType: "browser",
				Model: "not-a-candidate", Effort: "max", Background: background,
			})
			require.NoError(t, err)

			_, err = task.Execute(tool.WithCallID(context.Background(), "call-1"), params)
			if !background {
				require.ErrorIs(t, err, tool.ErrSuspend)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, "not-a-candidate", sp.lastReq.Model)
			assert.Equal(t, "cheap", sp.lastReq.AgentModel)
			assert.Equal(t, "max", sp.lastReq.ReasoningLevel)

			description := task.Description()
			assert.Contains(t, description, "Also has built-in tools: read, write.")
			assert.Contains(t, description, "Browser runs on a fixed model")
			assert.Contains(t, description, "model and effort parameters for it are ignored")
		})
	}
}

func TestTaskToolLiteralInheritIsOmitted(t *testing.T) {
	t.Parallel()

	for _, background := range []bool{false, true} {
		for _, effort := range []string{"", "high"} {
			t.Run(fmt.Sprintf("background_%t/effort_%s", background, effort), func(t *testing.T) {
				t.Parallel()

				omitted, inherited := &mockSpawner{}, &mockSpawner{}
				models := []config.ModelEntry{{ID: "tagged", Name: "Candidate", Tags: []string{"fast"}}}
				omittedTool := newTestTaskTool(omitted, 7, nil, models, registry.BrowserSettings{}, false)
				inheritedTool := newTestTaskTool(inherited, 7, nil, models, registry.BrowserSettings{}, false)
				params := TaskParams{
					Prompt: "do", Description: "do", SubagentType: "general", Effort: effort, Background: background,
				}
				omittedParams, err := json.Marshal(params)
				require.NoError(t, err)
				params.Model = "inherit"
				inheritedParams, err := json.Marshal(params)
				require.NoError(t, err)

				ctx := tool.WithCallID(context.Background(), "inherit-call")
				omittedResult, omittedErr := omittedTool.Execute(ctx, omittedParams)
				inheritedResult, inheritedErr := inheritedTool.Execute(ctx, inheritedParams)
				if background {
					require.NoError(t, omittedErr)
					require.NoError(t, inheritedErr)
				} else {
					require.ErrorIs(t, omittedErr, tool.ErrSuspend)
					require.ErrorIs(t, inheritedErr, tool.ErrSuspend)
				}

				assert.Equal(t, omittedResult, inheritedResult)
				assert.Equal(t, omitted.lastReq, inherited.lastReq)
				assert.Empty(t, inherited.lastReq.Model)
				assert.Equal(t, effort, inherited.lastReq.ReasoningLevel)
				assert.Equal(t, 1, inherited.spawnCount)
			})
		}
	}
}

func TestTaskToolInheritIsExactWord(t *testing.T) {
	t.Parallel()

	for _, model := range []string{"Inherit", " inherit"} {
		t.Run(model, func(t *testing.T) {
			t.Parallel()

			sp := &mockSpawner{}
			task := newTestTaskTool(
				sp,
				7,
				nil,
				[]config.ModelEntry{
					{ID: "tagged", Name: "Candidate", Tags: []string{"fast"}},
				},
				registry.BrowserSettings{},
				false,
			)
			params, err := json.Marshal(TaskParams{
				Prompt: "do", Description: "do", SubagentType: "general", Model: model, Background: true,
			})
			require.NoError(t, err)

			_, err = task.Execute(tool.WithCallID(context.Background(), "inherit-call"), params)
			require.ErrorContains(t, err, "is not an advertised tagged subagent candidate")
			assert.Zero(t, sp.spawnCount)
		})
	}
}

func TestTaskToolEffort(t *testing.T) {
	t.Parallel()

	for _, background := range []bool{false, true} {
		for _, effort := range []string{"", "high", "ultra"} {
			t.Run(fmt.Sprintf("background_%t/effort_%s", background, effort), func(t *testing.T) {
				t.Parallel()
				sp := &mockSpawner{}
				task := taskToolWith(sp)
				params, err := json.Marshal(TaskParams{
					Prompt: "inspect", Description: "inspect", SubagentType: "general",
					Effort: effort, Background: background,
				})
				require.NoError(t, err)
				_, err = task.Execute(tool.WithCallID(context.Background(), "effort-call"), params)
				if background {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, tool.ErrSuspend)
				}
				assert.Equal(t, effort, sp.lastReq.ReasoningLevel)
			})
		}
	}

	t.Run("pinned browser without configured effort", func(t *testing.T) {
		t.Parallel()
		sp := &mockSpawner{}
		task := newTestTaskTool(sp, 7, nil, nil, registry.BrowserSettings{Model: "cheap"}, true).(*taskTool)
		params, err := json.Marshal(TaskParams{
			Prompt: "browse", Description: "browse", SubagentType: "browser", Effort: "high", Background: true,
		})
		require.NoError(t, err)
		_, err = task.Execute(tool.WithCallID(context.Background(), "effort-call"), params)
		require.NoError(t, err)
		assert.Equal(t, "high", sp.lastReq.ReasoningLevel)
		assert.Empty(t, sp.lastReq.Model)
	})
}

func TestTaskToolUnpinnedBrowserKeepsModelPrecedence(t *testing.T) {
	t.Parallel()

	sp := &mockSpawner{}
	task := newTestTaskTool(sp, 7, nil, []config.ModelEntry{{ID: "tagged", Tags: []string{"fast"}}},
		registry.BrowserSettings{}, true).(*taskTool)
	ctx := tool.WithCallID(context.Background(), "call-1")

	bad, _ := json.Marshal(
		TaskParams{Prompt: "b", Description: "b", SubagentType: "browser", Model: "nope", Background: true},
	)
	_, err := task.Execute(ctx, bad)
	require.ErrorContains(t, err, `model "nope" is not an advertised tagged subagent candidate`)

	good, _ := json.Marshal(
		TaskParams{Prompt: "b", Description: "b", SubagentType: "browser", Model: "tagged", Background: true},
	)
	_, err = task.Execute(ctx, good)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.SubagentSpawn{
		ParentID: 7, AgentType: "browser", Prompt: "b", Model: "tagged", TaskCallID: "call-1",
	}, sp.lastReq)
	assert.NotContains(t, task.Description(), "Also has built-in tools")
	assert.NotContains(t, task.Description(), "fixed model")
}
