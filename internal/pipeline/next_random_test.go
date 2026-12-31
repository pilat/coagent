package pipeline

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

// Random pipelines with loops in loops: waiting for a loop must never make two blocks wait for each other.
func TestNext_NeverGetsStuckAndAlwaysEnds(t *testing.T) {
	t.Parallel()
	source := rand.New(rand.NewPCG(7, 1))
	walked := 0
	for walked < 1000 {
		definition, connections := randomPipeline(source)
		if len(Validate(definition, anyModel, config.CheckBoxImage)) > 0 {
			continue
		}
		walked++
		executions := follow(definition, nil)
		for step := 0; ; step++ {
			running := slices.IndexFunc(
				executions,
				func(e Execution) bool { return e.State == controllerapi.BlockRunning },
			)
			if running < 0 {
				break
			}
			require.Less(t, step, 5000, "%v", connections)
			for next := range executions {
				if executions[next].State == controllerapi.BlockRunning && source.IntN(3) == 0 {
					running = next
				}
			}
			ended := &executions[running]
			ended.State = controllerapi.BlockDone
			if source.IntN(2) == 0 {
				ended.State = controllerapi.BlockFailed
			}
			if source.IntN(12) == 0 {
				ended.State = controllerapi.BlockStopped
			}
			ended.Held, ended.DeadEnd = Judge(definition, ended.Block, ended.State, executions, Values{})
			executions = follow(definition, executions)
		}
		now := slices.DeleteFunc(slices.Clone(executions), func(e Execution) bool { return e.Counted != CountedNow })
		require.Len(
			t,
			now,
			len(definition.Blocks),
			"each block ends or is skipped, once: %v %+v",
			connections,
			executions,
		)
	}
}

func randomPipeline(source *rand.Rand) (controllerapi.Pipeline, []string) {
	names := "ABCDEFGH"[:2+source.IntN(6)]
	connections := []string{">A"}
	if source.IntN(3) == 0 {
		connections = append(connections, ">B")
	}
	for from := range names {
		for to := range names {
			if source.IntN(4) != 0 {
				continue
			}
			connection := names[from:from+1] + string(">!*"[source.IntN(3)]) + names[to:to+1]
			if to <= from || source.IntN(2) == 0 {
				connection += fmt.Sprintf("/%d", 1+source.IntN(3))
			}
			connections = append(connections, connection)
		}
	}
	return pipelinetest.Connected(names, connections...), connections
}

// follow applies the move to the executions as the store does.
func follow(definition controllerapi.Pipeline, executions []Execution) []Execution {
	move := Next(definition, executions)
	for i := range executions {
		if executions[i].Counted == CountedNow && slices.Contains(move.Round, executions[i].Block) {
			executions[i].Counted = CountedRound
		}
	}
	for _, block := range move.Skip {
		executions = append(
			executions,
			Execution{Block: block.Name, State: controllerapi.BlockSkipped, Counted: CountedNow},
		)
	}
	for _, block := range move.Start {
		executions = append(
			executions,
			Execution{Block: block.Name, State: controllerapi.BlockRunning, Counted: CountedNow},
		)
	}
	return executions
}
