package daemon

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/llmwire"
)

func TestHarnessScenario_ARestartInTheMiddleOfAnItemResumesItsAIBlock(t *testing.T) {
	hold, entered := blockedRespond(t)
	first := newHarness(t, harnessOptions{respond: func(model string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "Check two") {
			return hold(model, messages)
		}
		return textReply("checked one")
	}})
	id := first.startRun(scenarioGroup(aiBlock("Check", "Check {{item}}")),
		map[string]string{"todo": "one\ntwo\nthree"})
	waitForScenarioSignal(t, entered, "the second item's AI block")
	before := first.runDetails(id).Executions
	require.Len(t, before, 3)
	require.Equal(t, controllerapi.BlockDone, before[1].State)
	require.Equal(t, controllerapi.BlockRunning, before[2].State)

	second := first.restart(func(_ string, messages []llmwire.Message) *llmwire.Response {
		switch {
		case hasUserContaining(messages, "Check two"):
			return textReply("checked two")
		case hasUserContaining(messages, "Check three"):
			return textReply("checked three")
		default:
			t.Error("the first item was already done")
			return textReply("unexpected item")
		}
	})
	require.NoError(t, second.mgr.Start(second.ctx))
	after := second.waitRun(id, controllerapi.RunSucceeded).Executions
	require.Len(t, after, 4)
	assert.Equal(t, before[0].ID, after[0].ID)
	assert.Equal(t, before[1], after[1])
	assert.Equal(t, before[2].ID, after[2].ID)
	assert.Equal(t, before[2].SessionID, after[2].SessionID)
	text, err := second.mgr.pipelines.HandedOn(second.ctx, after[0].ID)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"item":"one","state":"done","block":"Check","output":"checked one"},
		{"item":"two","state":"done","block":"Check","output":"checked two"},
		{"item":"three","state":"done","block":"Check","output":"checked three"}]`, text)
}

func TestHarnessScenario_ARestartInTheMiddleOfAnItemFailsOnlyItsCommand(t *testing.T) {
	held := newHeldCommand()
	first := newHarness(t, harnessOptions{
		respond: trivialRespond,
		runCommand: func(ctx context.Context, command environment.Command, stdout, stderr io.Writer) (int, error) {
			if command.Environment["COAGENT_ITEM"] == "two" {
				return held.run(ctx, command, stdout, stderr)
			}
			_, _ = io.WriteString(stdout, "pushed "+command.Environment["COAGENT_ITEM"])
			return 0, nil
		},
	})
	definition := scenarioGroup(aiBlock("Do", "{{item}}"))
	group := definition.Blocks[0].Group
	group.Blocks = append(group.Blocks, bashBlock("Push", "push"))
	group.Connections = append(group.Connections, after("Do", "Push"))
	id := first.startRun(definition, map[string]string{"todo": "one\ntwo\nthree"})
	waitForScenarioSignal(t, held.started, "the second item's command")
	_, err := first.db.ExecContext(first.ctx, `CREATE TABLE group_end_order (item_state TEXT);
		CREATE TRIGGER record_group_end AFTER UPDATE OF state ON run_blocks
		WHEN OLD.items IS NOT NULL AND OLD.state = 'running' AND NEW.state = 'failed'
		BEGIN
			INSERT INTO group_end_order
			SELECT state FROM run_blocks WHERE group_id = NEW.id AND block = 'Push' AND item = 2 AND counted = 'now';
		END`)
	require.NoError(t, err)
	first.opts.runCommand = func(_ context.Context, command environment.Command, stdout, _ io.Writer) (int, error) {
		_, _ = io.WriteString(stdout, "pushed "+command.Environment["COAGENT_ITEM"])
		return 0, nil
	}

	second := first.restart(nil)
	require.NoError(t, second.mgr.Start(second.ctx))
	second.waitRun(id, controllerapi.RunFailed)
	assert.Equal(t, "item 2 of 3 failed at Push: "+interruptedByRestart, second.execution(id, "Each").Reason)
	var endedBeforeItem int
	require.NoError(t, second.db.QueryRowContext(second.ctx,
		`SELECT COUNT(*) FROM group_end_order WHERE item_state = 'running'`).Scan(&endedBeforeItem))
	assert.Zero(t, endedBeforeItem, "boot must not fail the group while its command is still running")

	require.NoError(t, second.mgr.RunAgain(second.ctx, id, "Push", 2))
	details := second.waitRun(id, controllerapi.RunSucceeded)
	assert.Len(t, details.Executions, 8, "the group, two blocks for each of three items, and only one command again")
	text, err := second.mgr.pipelines.HandedOn(second.ctx, second.execution(id, "Each").ID)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"item":"one","state":"done","block":"Push","output":"pushed one"},`+
		`{"item":"two","state":"done","block":"Push","output":"pushed two"},`+
		`{"item":"three","state":"done","block":"Push","output":"pushed three"}]`, text)
}

func TestHarnessScenario_ARestartGoesOnAfterAnInterruptedItemCommand(t *testing.T) {
	held := newHeldCommand()
	first := newHarness(t, harnessOptions{respond: trivialRespond, runCommand: func(
		ctx context.Context, command environment.Command, stdout, stderr io.Writer,
	) (int, error) {
		if command.Environment["COAGENT_ITEM"] == "two" {
			return held.run(ctx, command, stdout, stderr)
		}
		_, _ = io.WriteString(stdout, "pushed one")
		return 0, nil
	}})
	definition := scenarioGroup(bashBlock("Push", "push"))
	definition.Blocks[0].Group.ForEach.GoOn = true
	id := first.startRun(definition, map[string]string{"todo": "one\ntwo\nthree"})
	waitForScenarioSignal(t, held.started, "the second item's command")
	before := first.runDetails(id).Executions
	require.Len(t, before, 3)
	require.Equal(t, controllerapi.BlockRunning, before[2].State)

	first.opts.runCommand = func(_ context.Context, command environment.Command, stdout, _ io.Writer) (int, error) {
		assert.Equal(t, "three", command.Environment["COAGENT_ITEM"])
		_, _ = io.WriteString(stdout, "pushed three")
		return 0, nil
	}
	second := first.restart(nil)
	require.NoError(t, second.mgr.Start(second.ctx))
	after := second.waitRun(id, controllerapi.RunFailed).Executions
	require.Len(t, after, 4)
	assert.Equal(t, before[1], after[1])
	assert.Equal(t, before[2].ID, after[2].ID)
	assert.Equal(t, controllerapi.BlockFailed, after[2].State)
	assert.Equal(t, interruptedByRestart, after[2].Reason)
	assert.Equal(t, 3, after[3].Item)
	assert.Equal(t, controllerapi.BlockDone, after[3].State)
}

func scenarioGroup(block controllerapi.Block) controllerapi.Pipeline {
	return controllerapi.Pipeline{
		Inputs: []controllerapi.PipelineInput{{Name: "todo"}},
		Blocks: []controllerapi.Block{{
			Name: "Each", Kind: controllerapi.BlockKindGroup,
			Group: &controllerapi.GroupSettings{
				ForEach:     &controllerapi.ForEach{List: "{{input.todo}}"},
				Blocks:      []controllerapi.Block{block},
				Connections: []controllerapi.Connection{after("", block.Name)},
			},
		}},
		Connections: []controllerapi.Connection{after("", "Each")},
	}
}
