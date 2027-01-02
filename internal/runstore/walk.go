package runstore

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

// walk is one way through connected blocks: the run's own, or that of one item through the inside of a group.
type walk struct {
	run
	// blocks is what is walked: the run's pipeline or the inside of the group.
	blocks controllerapi.Pipeline
	// group is the execution of the group; its ID is 0 for the run's own walk.
	group pipeline.Execution
	item  int
}

// outer is the run's own way, which its groups are blocks of.
func (r run) outer() walk { return walk{run: r, blocks: r.definition} }

func (r run) inside(group pipeline.Execution, item int) walk {
	return walk{run: r, blocks: pipeline.Inside(r.definition, r.block(group.Block)), group: group, item: item}
}

// block returns a block of the pipeline itself.
func (r run) block(name string) controllerapi.Block {
	index := slices.IndexFunc(r.definition.Blocks, func(block controllerapi.Block) bool { return block.Name == name })
	if index < 0 {
		return controllerapi.Block{}
	}

	return r.definition.Blocks[index]
}

// forEach returns nil for a walk that no list has led to.
func (w walk) forEach() *controllerapi.ForEach {
	if settings := w.block(w.group.Block).Group; settings != nil {
		return settings.ForEach
	}

	return nil
}

func (w walk) currentItem() *pipeline.Item {
	each := w.forEach()
	if each == nil {
		return nil
	}

	return pipeline.NewItem(*each, w.group.Items, w.item)
}

// walkTx returns the walk that an execution belongs to.
func walkTx(ctx context.Context, tx *sql.Tx, current run, execution pipeline.Execution) (walk, error) {
	if execution.GroupID == 0 {
		return current.outer(), nil
	}

	group, err := scanExecution(tx.QueryRowContext(ctx,
		`SELECT `+executionColumns+` FROM run_blocks WHERE id = ?`, execution.GroupID))
	if err != nil {
		return walk{}, fmt.Errorf("load the group of execution %d: %w", execution.ID, err)
	}

	return current.inside(group, execution.Item), nil
}
