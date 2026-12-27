package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestTaskTool_OnlyTaggedModelsAreExplicitCandidates(t *testing.T) {
	sp := &mockSpawner{}
	tt := newTestTaskTool(sp, 7, nil, []sessionwire.CatalogModel{
		{
			ID:   "tagged",
			Name: "Candidate",
			Tags: []string{"coding", "fast"},
		},
	}, sessionwire.Browser{}, false)

	assert.Contains(t, tt.Description(), "inherit (default)")
	assert.Contains(t, tt.Description(), "tagged: Candidate (tags: coding, fast)")
	assert.NotContains(t, tt.Description(), "untagged")

	ctx := tool.WithCallID(context.Background(), "candidate-call")
	valid, _ := json.Marshal(
		TaskParams{
			Prompt:       "do",
			Description:  "do",
			SubagentType: "general",
			Model:        "tagged",
			Background:   true,
		},
	)
	_, err := tt.Execute(ctx, valid)
	require.NoError(t, err)
	assert.Equal(t, 1, sp.spawnCount)

	invalid, _ := json.Marshal(
		TaskParams{
			Prompt:       "do",
			Description:  "do",
			SubagentType: "general",
			Model:        "untagged",
			Background:   true,
		},
	)
	_, err = tt.Execute(ctx, invalid)
	require.Error(t, err)
	assert.Equal(t, 1, sp.spawnCount)
}

func TestTaskTool_AdvertisesInheritanceWithoutTaggedModels(t *testing.T) {
	tt := newTestTaskTool(&mockSpawner{}, 7, nil, nil, sessionwire.Browser{}, false)

	assert.Contains(t, tt.Description(), "inherit (default): use the current session model")
	assert.NotContains(t, tt.Description(), "untagged")
}

func TestTaskToolPinnedBrowserIgnoresModelParameter(t *testing.T) {
	t.Parallel()

	for _, background := range []bool{false, true} {
		t.Run(fmt.Sprintf("background_%t", background), func(t *testing.T) {
			t.Parallel()

			sp := &mockSpawner{}
			task := newTestTaskTool(sp, 7, nil, []sessionwire.CatalogModel{{
				ID:   "tagged",
				Tags: []string{"fast"},
			}},
				sessionwire.Browser{
					Model:  "cheap",
					Effort: "low",
					Tools:  []string{"write", "read"},
				}, true).(*taskTool)
			params, err := json.Marshal(TaskParams{
				Prompt:       "browse",
				Description:  "browse",
				SubagentType: "browser",
				Model:        "not-a-candidate",
				Effort:       "max",
				Background:   background,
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

func TestTaskToolUnpinnedBrowserKeepsModelPrecedence(t *testing.T) {
	t.Parallel()

	sp := &mockSpawner{}
	task := newTestTaskTool(sp, 7, nil, []sessionwire.CatalogModel{{
		ID:   "tagged",
		Tags: []string{"fast"},
	}},
		sessionwire.Browser{}, true).(*taskTool)
	ctx := tool.WithCallID(context.Background(), "call-1")

	bad, _ := json.Marshal(
		TaskParams{
			Prompt:       "b",
			Description:  "b",
			SubagentType: "browser",
			Model:        "nope",
			Background:   true,
		},
	)
	_, err := task.Execute(ctx, bad)
	require.ErrorContains(t, err, `model "nope" is not an advertised tagged subagent candidate`)

	good, _ := json.Marshal(
		TaskParams{
			Prompt:       "b",
			Description:  "b",
			SubagentType: "browser",
			Model:        "tagged",
			Background:   true,
		},
	)
	_, err = task.Execute(ctx, good)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.SubagentSpawn{
		ParentID:   7,
		AgentType:  "browser",
		Prompt:     "b",
		Model:      "tagged",
		TaskCallID: "call-1",
	}, sp.lastReq)
	assert.NotContains(t, task.Description(), "Also has built-in tools")
	assert.NotContains(t, task.Description(), "fixed model")
}
