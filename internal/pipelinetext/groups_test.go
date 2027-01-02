package pipelinetext

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestRunText_ShowsOneItemOfAGroup(t *testing.T) {
	t.Parallel()
	each := func(id int64, item int, block string, state controllerapi.BlockState) controllerapi.BlockExecution {
		return controllerapi.BlockExecution{ID: id, GroupID: 1, Item: item, Block: block, State: state, Attempt: 1}
	}
	failed := each(5, 2, "Lint", controllerapi.BlockFailed)
	failed.DeadEnd = true
	replaced := each(4, 2, "Lint", controllerapi.BlockStopped)
	replaced.Earlier = true
	details := controllerapi.RunDetails{
		Run: controllerapi.Run{ID: 12, PipelineName: "Ship", State: controllerapi.RunRunning, StartedAt: time.Now()},
		Executions: []controllerapi.BlockExecution{
			{
				ID:      1,
				Block:   "Each",
				State:   controllerapi.BlockRunning,
				Attempt: 1,
				Items:   []string{"one", "two", "three", "four"},
			},
			each(2, 1, "Do", controllerapi.BlockDone),
			each(3, 2, "Do", controllerapi.BlockDone),
			replaced,
			failed,
			each(6, 3, "Do", controllerapi.BlockRunning),
		},
	}
	_, text, _ := strings.Cut(RunText(details, 0), "\n")
	assert.Equal(t, `- Each: running
  4 items: 1 done, failed: 2, running: 3, not started: 1 more
  item 3 "three":
  - Do: running`, text)
	_, text, _ = strings.Cut(RunText(details, 2), "item 2 ")
	assert.Equal(t, `"two":
  - Do: done
  - Lint: stopped
  - Lint: failed, nothing followed although something should have`, text)
	assert.Equal(t, "Output of Lint, item 2, attempt 1: nothing", OutputText(Output{Execution: failed}))
}

func TestRunText_AContinuedGroupShowsTheItemAtWork(t *testing.T) {
	t.Parallel()
	each := func(id int64, item int, state controllerapi.BlockState, earlier bool) controllerapi.BlockExecution {
		return controllerapi.BlockExecution{ID: id, GroupID: 1, Item: item, Block: "Do", State: state, Earlier: earlier}
	}
	_, text, _ := strings.Cut(RunText(controllerapi.RunDetails{Executions: []controllerapi.BlockExecution{
		{ID: 1, Block: "Each", State: controllerapi.BlockRunning, Items: []string{"one", "two", "three"}},
		each(2, 1, controllerapi.BlockFailed, true), each(3, 2, controllerapi.BlockFailed, true),
		each(4, 3, controllerapi.BlockDone, false), each(5, 1, controllerapi.BlockRunning, false),
	}}, 0), "\n")
	assert.Equal(t, `- Each: running
  3 items: 1 done, running: 1, not started: 1 more
  item 1 "one":
  - Do: failed
  - Do: running`, text)
}

func TestRunText_AGroupWithoutAListRanOnce(t *testing.T) {
	t.Parallel()
	details := controllerapi.RunDetails{
		Pipeline: controllerapi.Pipeline{Blocks: []controllerapi.Block{
			{Name: "Each", Kind: controllerapi.BlockKindGroup, Group: &controllerapi.GroupSettings{}},
		}},
		Executions: []controllerapi.BlockExecution{
			{ID: 1, Block: "Each", State: controllerapi.BlockDone, Items: []string{""}},
			{ID: 2, Block: "Do", GroupID: 1, Item: 1, State: controllerapi.BlockDone},
		},
	}
	_, text, _ := strings.Cut(RunText(details, 0), "\n")
	assert.Equal(t, "- Each: done\n  ran once:\n  - Do: done", text)
}

func TestDocument_KeepsAGroup(t *testing.T) {
	t.Parallel()
	const document = `{"name":"Ship","blocks":[{"name":"Each","kind":"group","group":{"for_each":{"list":"{{S}}","go_on":true},
"blocks":[{"name":"Do","kind":"ai","ai":{"message":"{{item}}"}}],"connections":[{"to":"Do"}]}}],"connections":[{"to":"Each"}]}`
	read, err := ParseDocument([]byte(document))
	require.NoError(t, err)
	shown, err := DocumentText(read)
	require.NoError(t, err)
	_, text, _ := strings.Cut(shown, "\n\n")
	again, err := ParseDocument([]byte(text))
	require.NoError(t, err)
	assert.Equal(t, read, again)
	assert.Contains(t, PipelinesText([]controllerapi.Pipeline{read}), "Each (group of Do (ai), for each of {{S}})")
}
