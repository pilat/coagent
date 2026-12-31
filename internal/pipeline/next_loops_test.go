package pipeline

import (
	"testing"

	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestNext_RepairRounds(t *testing.T) {
	t.Parallel()
	repair := pipelinetest.Connected("ILPF", ">I", "I>L", "L>P", "L!F/2", "F>L")

	testNextCases(t, []nextCase{
		{
			name: "a block that a way back leads to does not wait for it", definition: repair, executions: "I:done>L",
			start: "L", state: nextRunning,
		},
		{
			name: "a failure within the limit is repaired", definition: repair, executions: "I:done>L L:failed>F",
			start: "F", state: nextRunning,
		},
		{
			name: "a repair leads back", definition: repair, executions: "I:done>L L:failed>F P:skipped F:done>L",
			start: "L", round: "F L P", state: nextRunning,
		},
		{
			name: "the second round succeeds", definition: repair,
			executions: "I:done>L ~L:failed>F ~P:skipped ~F:done>L L:done>P", start: "P", skip: "F", state: nextRunning,
		},
		{
			name: "a dead end after used-up repairs", definition: repair,
			executions: "I:done>L ~L:failed>F ~F:done>L L:failed!", skip: "FP", state: nextFailed,
		},
	})
}

func TestNext_WaysBack(t *testing.T) {
	t.Parallel()
	shorter := pipelinetest.Connected("ILP", ">I", "I>L", "L>P", "L!I/2")
	middle := pipelinetest.Connected("ABCD", ">A", "A>B", "B>C", "C>D", "C!B/1")
	itself := pipelinetest.Connected("AB", ">A", "A!A/2", "A>B")

	testNextCases(t, []nextCase{
		{
			name: "straight back to the start of the work", definition: shorter, executions: "I:done>L L:failed>I",
			start: "I", round: "I L P", state: nextRunning,
		},
		{
			name: "back into the middle keeps what came before", definition: middle,
			executions: "A:done>B B:done>C C:failed>B", start: "B", round: "B C D", state: nextRunning,
		},
		{
			name:       "a block can go back to itself",
			definition: itself,
			executions: "A:failed>A",
			start:      "A",
			round:      "A B",
			state:      nextRunning,
		},
	})
}

func TestNext_LoopOutput(t *testing.T) {
	t.Parallel()
	reported := pipelinetest.Connected("ILRF", ">I", "I>L", "L*R", "L!F/2", "F>L")

	testNextCases(t, []nextCase{
		{
			name: "what comes after a loop waits while it turns", definition: reported,
			executions: "I:done>L L:failed>R,F", start: "F", state: nextRunning,
		},
		{
			name: "and runs once it is over", definition: reported,
			executions: "I:done>L ~L:failed>R,F ~F:done>L L:done>R", start: "R", skip: "F", state: nextRunning,
		},
	})
}

func TestNext_JoinWaitsForLoop(t *testing.T) {
	t.Parallel()
	beside := pipelinetest.Connected("ILDPF", ">I", "I>L", "I>D", "L>P", "D>P", "L!F/3", "F>L")

	testNextCases(t, []nextCase{
		{
			name: "beside a loop", definition: beside, executions: "I:done>L,D", start: "LD", state: nextRunning,
		},
		{
			name: "a join waits for a loop that can still turn", definition: beside,
			executions: "I:done>L,D D:done>P L:failed>F", start: "F", state: nextRunning,
		},
		{
			name: "a join does not delay the way back", definition: beside,
			executions: "I:done>L,D D:done>P L:failed>F F:done>L", start: "L", round: "F L P", state: nextRunning,
		},
		{
			name: "a join starts once after the loop", definition: beside,
			executions: "I:done>L,D D:done>P ~L:failed>F ~F:done>L L:done>P", start: "P", skip: "F", state: nextRunning,
		},
		{
			name: "a join after a loop that is used up", definition: beside,
			executions: "I:done>L,D D:done>P ~L:failed>F ~F:done>L L:failed!", skip: "FP", state: nextFailed,
		},
	})
}

func TestNext_NestedJoins(t *testing.T) {
	t.Parallel()
	afterNested := pipelinetest.Connected("ABCDE", ">A", "A>B", "B>C", "C!B/2", "C>D", "D!A/2", "D>E", "A>E")

	testNextCases(t, []nextCase{
		{
			name: "a join waits for an inner and an outer loop", definition: afterNested,
			executions: "A:done>B,E B:done>C", start: "C", state: nextRunning,
		},
		{
			name: "a join after a nested loop that turns", definition: afterNested,
			executions: "A:done>B,E B:done>C C:done>D D:failed>A", start: "A", round: "A B C D E", state: nextRunning,
		},
		{
			name: "a join after a nested loop", definition: afterNested,
			executions: "A:done>B,E ~B:done>C ~C:failed>B B:done>C C:done>D D:done>E", start: "E", state: nextRunning,
		},
	})
}

func TestNext_ParallelWaysBack(t *testing.T) {
	t.Parallel()
	twoWaysBack := pipelinetest.Connected("ILTP", ">I", "I>L", "I>T", "L!I/2", "T!I/2", "L>P", "T>P")

	testNextCases(t, []nextCase{
		{
			name: "two ways back to one block do not wait for each other", definition: twoWaysBack,
			executions: "I:done>L,T", start: "LT", state: nextRunning,
		},
		{
			name: "a way back waits for what runs beside it", definition: twoWaysBack,
			executions: "I:done>L,T L:failed>I T:running", state: nextRunning,
		},
		{
			name: "and is taken when that ends", definition: twoWaysBack,
			executions: "I:done>L,T L:failed>I T:done>P", start: "I", round: "I L P T", state: nextRunning,
		},
	})
}

func TestNext_NestedWaysBack(t *testing.T) {
	t.Parallel()
	nested := pipelinetest.Connected("ABCD", ">A", "A>B", "B>C", "C!B/2", "C>D", "D!A/2")

	testNextCases(t, []nextCase{
		{
			name: "an inner way back leaves the outer rounds alone", definition: nested,
			executions: "A:done>B B:done>C C:failed>B", start: "B", round: "B C D", state: nextRunning,
		},
		{
			name:       "an outer way back begins an inner round",
			definition: nested,
			executions: "A:done>B ~B:done>C ~C:failed>B B:done>C C:done>D D:failed>A",
			start:      "A",
			round:      "A B C D",
			state:      nextRunning,
		},
	})
}
