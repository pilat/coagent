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

func TestTaskToolLiteralInheritIsOmitted(t *testing.T) {
	t.Parallel()

	for _, background := range []bool{false, true} {
		for _, effort := range []string{"", "high"} {
			t.Run(fmt.Sprintf("background_%t/effort_%s", background, effort), func(t *testing.T) {
				t.Parallel()

				omitted := &mockSpawner{}
				inherited := &mockSpawner{}
				models := []sessionwire.CatalogModel{{
					ID:   "tagged",
					Name: "Candidate",
					Tags: []string{"fast"},
				}}
				omittedTool := newTestTaskTool(omitted, 7, nil, models, sessionwire.Browser{}, false)
				inheritedTool := newTestTaskTool(inherited, 7, nil, models, sessionwire.Browser{}, false)
				params := TaskParams{
					Prompt:       "do",
					Description:  "do",
					SubagentType: "general",
					Effort:       effort,
					Background:   background,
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
				[]sessionwire.CatalogModel{
					{
						ID:   "tagged",
						Name: "Candidate",
						Tags: []string{"fast"},
					},
				},
				sessionwire.Browser{},
				false,
			)
			params, err := json.Marshal(TaskParams{
				Prompt:       "do",
				Description:  "do",
				SubagentType: "general",
				Model:        model,
				Background:   true,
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
					Prompt:       "inspect",
					Description:  "inspect",
					SubagentType: "general",
					Effort:       effort,
					Background:   background,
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
		task := newTestTaskTool(sp, 7, nil, nil, sessionwire.Browser{Model: "cheap"}, true).(*taskTool)
		params, err := json.Marshal(TaskParams{
			Prompt:       "browse",
			Description:  "browse",
			SubagentType: "browser",
			Effort:       "high",
			Background:   true,
		})
		require.NoError(t, err)
		_, err = task.Execute(tool.WithCallID(context.Background(), "effort-call"), params)
		require.NoError(t, err)
		assert.Equal(t, "high", sp.lastReq.ReasoningLevel)
		assert.Empty(t, sp.lastReq.Model)
	})
}
