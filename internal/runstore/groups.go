package runstore

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

// startGroupTx fixes the list of a group and starts its blocks for the first item. A group without an item, or with
// a list that cannot be read, ends at once: the second value is its end.
func (s *Store) startGroupTx(
	ctx context.Context, tx *sql.Tx, at walk, block controllerapi.Block, data pipeline.Values,
) ([]Command, *pipeline.Execution, error) {
	items, refusal := groupItems(block, data)

	group, err := insertGroupTx(ctx, tx, at, block.Name, items)
	if err != nil {
		return nil, nil, err
	}

	if len(items) > 0 {
		progress, err := s.advanceTx(ctx, tx, at.inside(group, 1))

		return progress.Commands, nil, err
	}

	end := pipeline.Output{State: controllerapi.BlockDone, Text: "[]"}
	if refusal != "" {
		end = pipeline.Output{State: controllerapi.BlockFailed, Reason: refusal}
	}

	group.State = end.State

	return nil, &group, endExecutionTx(ctx, tx, group.ID, end)
}

// groupItems gives a group without a list one empty item, so that both kinds are walked alike. The second value says
// why a list cannot be used.
func groupItems(block controllerapi.Block, data pipeline.Values) ([]json.RawMessage, string) {
	if block.Group.ForEach == nil {
		return []json.RawMessage{json.RawMessage(`""`)}, ""
	}

	items, err := data.Items(*block.Group.ForEach)
	if err != nil {
		return []json.RawMessage{}, err.Error()
	}

	return items, ""
}

func insertGroupTx(
	ctx context.Context, tx *sql.Tx, at walk, block string, items []json.RawMessage,
) (pipeline.Execution, error) {
	var list bytes.Buffer
	encoder := json.NewEncoder(&list)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(items); err != nil {
		return pipeline.Execution{}, fmt.Errorf("encode the list of group %q: %w", block, err)
	}

	id, err := insertExecutionTx(ctx, tx, at, block, 0, controllerapi.BlockRunning)
	if err != nil {
		return pipeline.Execution{}, err
	}

	encoded := bytes.TrimSuffix(list.Bytes(), []byte("\n"))
	if _, err := tx.ExecContext(ctx, `UPDATE run_blocks SET items = ? WHERE id = ?`, string(encoded), id); err != nil {
		return pipeline.Execution{}, fmt.Errorf("store the list of group %q: %w", block, err)
	}

	return pipeline.Execution{
		ID:      id,
		RunID:   at.id,
		Block:   block,
		State:   controllerapi.BlockRunning,
		Counted: pipeline.CountedNow,
		Items:   items,
	}, nil
}

// endItemTx goes on with the next item, or ends the group and moves the run on behind it.
func (s *Store) endItemTx(ctx context.Context, tx *sql.Tx, at walk, state controllerapi.RunState) (Progress, error) {
	items, err := itemsTx(ctx, tx, at.group.ID)
	if err != nil {
		return Progress{}, err
	}

	each := at.forEach()
	goesOn := state == controllerapi.RunSucceeded || state == controllerapi.RunFailed && each != nil && each.GoOn

	if next := nextItem(at.group, items); goesOn && next != 0 {
		return s.advanceTx(ctx, tx, at.inside(at.group, next))
	}

	end, err := groupEndTx(ctx, tx, at, items)
	if err != nil {
		return Progress{}, err
	}

	return s.followTx(ctx, tx, at.outer(), at.group, end)
}

// itemsTx returns the executions inside a group that count, by item.
func itemsTx(ctx context.Context, tx *sql.Tx, groupID int64) (map[int][]pipeline.Execution, error) {
	rows, err := tx.QueryContext(ctx, `SELECT `+executionColumns+` FROM run_blocks
		WHERE group_id = ? AND counted <> 'no' ORDER BY id`, groupID)
	if err != nil {
		return nil, fmt.Errorf("list the executions of group %d: %w", groupID, err)
	}

	executions, err := scanExecutions(rows)
	if err != nil {
		return nil, err
	}

	items := make(map[int][]pipeline.Execution)
	for _, execution := range executions {
		items[execution.Item] = append(items[execution.Item], execution)
	}

	return items, nil
}

// nextItem returns the first item that nothing has been carried out for, or 0.
func nextItem(group pipeline.Execution, items map[int][]pipeline.Execution) int {
	for number := 1; number <= len(group.Items); number++ {
		if len(items[number]) == 0 {
			return number
		}
	}

	return 0
}

func groupEndTx(
	ctx context.Context, tx *sql.Tx, at walk, items map[int][]pipeline.Execution,
) (controllerapi.BlockState, error) {
	ends := make([]pipeline.ItemEnd, 0, len(items))

	// An unfinished item that waits for its next turn has no result, and those after it still count.
	for number := 1; number <= len(at.group.Items); number++ {
		if len(items[number]) == 0 {
			continue
		}

		state, spoken := pipeline.Outcome(items[number])

		output, err := outputTx(ctx, tx, spoken.ID)
		if err != nil {
			return "", err
		}

		ends = append(ends, pipeline.ItemEnd{Number: number, State: state, Block: spoken.Block, Output: output})
	}

	end, err := pipeline.GroupOutput(at.block(at.group.Block), at.group.Items, ends, HandedOnBytes)
	if err != nil {
		return "", fmt.Errorf("collect the results of group %q: %w", at.group.Block, err)
	}

	return end.State, endExecutionTx(ctx, tx, at.group.ID, end)
}

func outputTx(ctx context.Context, tx *sql.Tx, executionID int64) (pipeline.Output, error) {
	var output pipeline.Output

	err := tx.QueryRowContext(ctx, `SELECT state, output, errors, output_cut, errors_cut, reason
		FROM run_blocks WHERE id = ?`, executionID).
		Scan(&output.State, &output.Text, &output.Errors, &output.TextCut, &output.ErrorsCut, &output.Reason)
	if err != nil {
		return pipeline.Output{}, fmt.Errorf("load what execution %d handed on: %w", executionID, err)
	}

	return output, nil
}

// reopenGroupTx lets an ended group go on: what came after it is replaced, and so are its unfinished items but one
// that the caller continues itself. Finished items stay as they are.
func reopenGroupTx(ctx context.Context, tx *sql.Tx, current run, group pipeline.Execution, continued int) error {
	around, err := executionsTx(ctx, tx, current.outer())
	if err != nil {
		return err
	}

	replaced := slices.DeleteFunc(pipeline.Following(current.definition, around, group.Block),
		func(execution pipeline.Execution) bool { return execution.ID == group.ID })

	items, err := itemsTx(ctx, tx, group.ID)
	if err != nil {
		return err
	}

	for number, executions := range items {
		state, _ := pipeline.Outcome(executions)
		if number != continued && state != controllerapi.RunSucceeded {
			replaced = append(replaced, executions...)
		}
	}

	if err := recountTx(ctx, tx, replaced, pipeline.CountedNo); err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`UPDATE run_blocks SET state = 'running', ended_at = NULL, held = '[]', dead_end = FALSE,
		output = '', output_cut = FALSE, errors = '', errors_cut = FALSE, reason = '' WHERE id = ?`,
		group.ID,
	)
	if err != nil {
		return fmt.Errorf("go on with group %q: %w", group.Block, err)
	}

	return setRunStateTx(ctx, tx, current.id, controllerapi.RunRunning)
}

// stopGroupsTx records the results after StopRun has stopped the blocks inside each group.
func stopGroupsTx(ctx context.Context, tx *sql.Tx, current run) error {
	executions, err := executionsTx(ctx, tx, current.outer())
	if err != nil {
		return err
	}

	for _, group := range executions {
		if group.Items == nil || group.State != controllerapi.BlockRunning {
			continue
		}

		items, err := itemsTx(ctx, tx, group.ID)
		if err != nil {
			return err
		}

		if _, err := groupEndTx(ctx, tx, current.inside(group, 1), items); err != nil {
			return err
		}
	}

	return nil
}
