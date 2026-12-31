package pipeline

import (
	"testing"

	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestNext_SideBySideWaysBack(t *testing.T) {
	t.Parallel()
	different := pipelinetest.Connected("ABC", ">A", "A>B", "A>C", "B!B/1", "C!A/1")
	shared := pipelinetest.Connected("ABC", ">A", "A>B", "A>C", "B!A/1", "C!A/1")

	testNextCases(t, []nextCase{
		{
			name: "the nearer way back turns first", definition: different,
			executions: "A:done>B,C B:failed>B C:failed>A", start: "B", round: "B", state: nextRunning,
		},
		{
			name: "the outer way back follows the nearer round", definition: different,
			executions: "A:done>B,C ~B:failed>B C:failed>A B:done", start: "A", round: "A B C", state: nextRunning,
		},
		{
			name: "two sources start their shared target once", definition: shared,
			executions: "A:done>B,C B:failed>A C:failed>A", start: "A", round: "A B C", state: nextRunning,
		},
		{
			name: "a way back waits for its running neighbour", definition: shared,
			executions: "A:done>B,C B:failed>A C:running", state: nextRunning,
		},
	})
}
