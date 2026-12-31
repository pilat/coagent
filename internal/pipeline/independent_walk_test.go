package pipeline_test

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

func oracleWalk(g oracleGraph, ending oracleEnding, totals *oracleTotals) error {
	history := []pipeline.Execution{}
	used := make([]int, len(g.document.Connections))
	trace := []string{}
	for range 2000 {
		move := pipeline.Next(g.document, history)
		trace = append(trace, fmt.Sprintf("move %+v", move))
		if err := g.checkMove(history, move); err != nil {
			return fmt.Errorf("%w\ntrace:\n%s\nhistory=%+v", err, strings.Join(trace, "\n"), history)
		}
		g.recordMove(history, move, totals)
		history = oracleApply(history, move)
		if expected := oracleRunState(history); move.State != expected {
			return fmt.Errorf("state %s, expected %s; trace=%s", move.State, expected, strings.Join(trace, "\n"))
		}
		index, state := ending(history)
		if index < 0 {
			return nil
		}
		history[index].State = state
		if err := g.checkEnd(&history[index], history, used, totals); err != nil {
			return fmt.Errorf("%w\ntrace:\n%s", err, strings.Join(trace, "\n"))
		}
		totals.ends++
		trace = append(trace, fmt.Sprintf("end %+v", history[index]))
	}
	return fmt.Errorf("run did not terminate; trace=%s", strings.Join(trace, "\n"))
}

func oracleApply(history []pipeline.Execution, move pipeline.Move) []pipeline.Execution {
	for i := range history {
		if history[i].Counted == pipeline.CountedNow && slices.Contains(move.Round, history[i].Block) {
			history[i].Counted = pipeline.CountedRound
		}
	}
	for _, block := range move.Skip {
		history = append(history, pipeline.Execution{
			Block: block.Name, State: controllerapi.BlockSkipped, Counted: pipeline.CountedNow,
		})
	}
	for _, block := range move.Start {
		history = append(history, pipeline.Execution{
			Block: block.Name, State: controllerapi.BlockRunning, Counted: pipeline.CountedNow,
		})
	}
	return history
}

func (g *oracleGraph) now(history []pipeline.Execution) []int {
	now := make([]int, g.size)
	for i := range now {
		now[i] = -1
	}
	for i, execution := range history {
		if execution.Counted == pipeline.CountedNow {
			now[g.indices[execution.Block]] = i
		}
	}
	return now
}

func oracleRunning(history []pipeline.Execution) []int {
	var running []int
	for i, execution := range history {
		if execution.Counted == pipeline.CountedNow && execution.State == controllerapi.BlockRunning {
			running = append(running, i)
		}
	}
	return running
}

func oracleRandomEnd(source *rand.Rand, history []pipeline.Execution) (int, controllerapi.BlockState) {
	running := oracleRunning(history)
	if len(running) == 0 {
		return -1, ""
	}
	state := []controllerapi.BlockState{
		controllerapi.BlockDone, controllerapi.BlockFailed, controllerapi.BlockStopped,
	}[source.Intn(3)]
	return running[source.Intn(len(running))], state
}

func oracleScriptedEnd(history []pipeline.Execution) (int, controllerapi.BlockState) {
	running := oracleRunning(history)
	for _, index := range running {
		if history[index].Block == "Z" {
			return index, controllerapi.BlockDone
		}
	}
	if len(running) == 0 {
		return -1, ""
	}
	index := running[0]
	switch history[index].Block {
	case "L", "G":
		return index, controllerapi.BlockFailed
	case "F":
		ended := 0
		for _, execution := range history {
			if execution.Block == "F" && oracleRealEnd(execution.State) {
				ended++
			}
		}
		if ended%2 != 0 {
			return index, controllerapi.BlockFailed
		}
	}
	return index, controllerapi.BlockDone
}

func oracleRunState(history []pipeline.Execution) controllerapi.RunState {
	state := controllerapi.RunSucceeded
	for _, execution := range history {
		if execution.Counted != pipeline.CountedNow {
			continue
		}
		if execution.State == controllerapi.BlockRunning {
			return controllerapi.RunRunning
		}
		if execution.State == controllerapi.BlockStopped {
			state = controllerapi.RunStopped
		} else if execution.DeadEnd && state != controllerapi.RunStopped {
			state = controllerapi.RunFailed
		}
	}
	return state
}

func oracleRealEnd(state controllerapi.BlockState) bool {
	return state == controllerapi.BlockDone || state == controllerapi.BlockFailed || state == controllerapi.BlockStopped
}
