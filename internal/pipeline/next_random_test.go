package pipeline

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

type nextRandomFeature struct {
	generated int
	taken     int
}

type nextRandomCoverage struct {
	pipelines        int
	backs            nextRandomFeature
	nested           nextRandomFeature
	joins            nextRandomFeature
	unlimitedBacks   nextRandomFeature
	conditions       nextRandomFeature
	selfLoops        nextRandomFeature
	repairLoops      nextRandomFeature
	unlimitedExample string
}

// Random pipelines with loops in loops: waiting for a loop must never make two blocks wait for each other.
func TestNext_NeverGetsStuckAndAlwaysEnds(t *testing.T) {
	t.Parallel()
	source := rand.New(rand.NewPCG(7, 1))
	coverage := nextRandomCoverage{}
	for coverage.pipelines < 1000 {
		definition, connections := randomPipeline(source)
		if len(Validate(definition, anyModel, config.CheckBoxImage, anyModel)) > 0 {
			continue
		}
		coverage.pipelines++
		routes := findPaths(definition)
		coverage.observeDefinition(definition, routes)
		executions := walkRandomPipeline(t, source, definition, connections, routes, &coverage)
		assertNextRunResolved(t, definition, executions)
	}
	walkMissingRandomFeatures(t, &coverage)
	t.Logf("coverage=%+v", coverage)
	for name, feature := range map[string]nextRandomFeature{
		"ways back": coverage.backs, "nested loops": coverage.nested, "joins": coverage.joins,
		"ways back bounded elsewhere": coverage.unlimitedBacks,
		"conditions":                  coverage.conditions, "self loops": coverage.selfLoops,
		"bounded repairs": coverage.repairLoops,
	} {
		assert.Positive(t, feature.generated, "%s generated", name)
		assert.Positive(t, feature.taken, "%s taken", name)
	}
}

func walkRandomPipeline(
	t *testing.T, source *rand.Rand, definition controllerapi.Pipeline, connections []string,
	routes paths, coverage *nextRandomCoverage,
) []Execution {
	t.Helper()
	executions := coverage.follow(definition, nil, routes, connections)
	for step := 0; ; step++ {
		running := slices.IndexFunc(executions, func(e Execution) bool { return e.State == controllerapi.BlockRunning })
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
		for _, connection := range definition.Connections {
			if connection.From == ended.Block && connection.Test != nil && slices.Contains(ended.Held, connection.To) {
				coverage.conditions.taken++
			}
		}
		executions = coverage.follow(definition, executions, routes, connections)
	}
	return executions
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
	definition := pipelinetest.Connected(names, connections...)
	for i := range definition.Blocks {
		kind := []controllerapi.BlockKind{
			controllerapi.BlockKindAI, controllerapi.BlockKindBash,
			controllerapi.BlockKindPython, controllerapi.BlockKindJavaScript,
		}[i%4]
		definition.Blocks[i].Kind = kind
		if kind.Command() {
			definition.Blocks[i].AI = nil
			definition.Blocks[i].Script = "work"
		}
	}
	return definition, connections
}

func (c *nextRandomCoverage) observeDefinition(definition controllerapi.Pipeline, routes paths) {
	for _, connection := range definition.Connections {
		if connection.Test != nil {
			c.conditions.generated++
		}
	}
	for _, back := range routes.back {
		c.backs.generated++
		if randomNestedBack(routes, back) {
			c.nested.generated++
		}
		if back.Limit == 0 {
			c.unlimitedBacks.generated++
			if back.From == "F" && back.To == "L" {
				c.repairLoops.generated++
			}
		}
		if back.From == back.To {
			c.selfLoops.generated++
		}
	}
	for _, block := range definition.Blocks {
		if randomIncoming(routes, block.Name) > 1 {
			c.joins.generated++
		}
	}
}

func (c *nextRandomCoverage) follow(
	definition controllerapi.Pipeline, history []Execution, routes paths, connections []string,
) []Execution {
	move := Next(definition, history)
	for _, block := range move.Start {
		if randomIncoming(routes, block.Name) > 1 {
			c.joins.taken++
		}
		if !slices.Contains(move.Round, block.Name) {
			continue
		}
		for _, back := range routes.back {
			if back.To != block.Name {
				continue
			}
			held := slices.ContainsFunc(history, func(e Execution) bool {
				return e.Counted == CountedNow && e.Block == back.From && slices.Contains(e.Held, back.To)
			})
			if held {
				c.observeBack(routes, back, connections)
				break
			}
		}
	}
	return follow(definition, history)
}

func (c *nextRandomCoverage) observeBack(routes paths, back controllerapi.Connection, connections []string) {
	c.backs.taken++
	if randomNestedBack(routes, back) {
		c.nested.taken++
	}
	if back.Limit == 0 {
		c.unlimitedBacks.taken++
		if back.From == "F" && back.To == "L" {
			c.repairLoops.taken++
		}
		if c.unlimitedExample == "" {
			c.unlimitedExample = strings.Join(connections, ", ")
		}
	}
	if back.From == back.To {
		c.selfLoops.taken++
	}
}

func randomNestedBack(routes paths, back controllerapi.Connection) bool {
	inner := routes.loops[back.To]
	for target, outer := range routes.loops {
		if target == back.To || len(inner) >= len(outer) {
			continue
		}
		inside := true
		for block := range inner {
			inside = inside && outer[block]
		}
		if inside {
			return true
		}
	}
	return false
}

func randomIncoming(routes paths, block string) int {
	count := 0
	for _, connection := range routes.ahead.Connections {
		if connection.To == block {
			count++
		}
	}
	return count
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
