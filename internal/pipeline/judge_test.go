package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

type judgeCase struct {
	name       string
	definition controllerapi.Pipeline
	block      string
	state      controllerapi.BlockState
	executions string
	output     string
	held       []string
	deadEnd    bool
}

func TestJudge_Outcomes(t *testing.T) {
	t.Parallel()
	branch := pipelinetest.Connected("ABCD", ">A", "A>B", "A!C", "A*D")

	testJudgeCases(t, []judgeCase{
		{name: "success", definition: branch, block: "A", state: controllerapi.BlockDone, held: []string{"B", "D"}},
		{name: "failure", definition: branch, block: "A", state: controllerapi.BlockFailed, held: []string{"C", "D"}},
		{
			name:       "a stop leads nowhere",
			definition: branch,
			block:      "A",
			state:      controllerapi.BlockStopped,
			held:       []string{},
		},
		{name: "the last block", definition: branch, block: "B", state: controllerapi.BlockDone, held: []string{}},
		{
			name: "a failure nobody handles", definition: branch, block: "B", state: controllerapi.BlockFailed,
			held: []string{}, deadEnd: true,
		},
	})
}

func TestJudge_Limits(t *testing.T) {
	t.Parallel()
	repair := pipelinetest.Connected("LPF", ">L", "L>P", "L!F/2", "F>L")
	onBack := pipelinetest.Connected("LF", ">L", "L!F", "F>L/2")

	testJudgeCases(t, []judgeCase{
		{
			name: "the last use within the limit", definition: repair, block: "L", state: controllerapi.BlockFailed,
			executions: "~L:failed>F ~L:done>P L:failed", held: []string{"F"},
		},
		{
			name: "a used-up limit", definition: repair, block: "L", state: controllerapi.BlockFailed,
			executions: "~L:failed>F ~L:failed>F L:failed", held: []string{}, deadEnd: true,
		},
		{
			name: "a used-up limit after a success", definition: onBack, block: "F", state: controllerapi.BlockDone,
			executions: "~F:done>L ~F:done>L F:done", held: []string{}, deadEnd: true,
		},
	})
}

func TestJudge_NearestWayBack(t *testing.T) {
	t.Parallel()
	twice := pipelinetest.Connected("ILP", ">I", "I>L", "L!I/1", "L!L/2", "L>P")

	testJudgeCases(t, []judgeCase{
		{
			name:       "only the nearer of two ways back holds",
			definition: twice,
			block:      "L",
			state:      controllerapi.BlockFailed,
			executions: "~L:failed>L L:failed",
			held:       []string{"L"},
		},
		{
			name: "the other one when that is used up", definition: twice, block: "L", state: controllerapi.BlockFailed,
			executions: "~L:failed>L ~L:failed>L L:failed", held: []string{"I"},
		},
	})
}

func TestJudge_Conditions(t *testing.T) {
	t.Parallel()
	tested := pipelinetest.Connected("ABC", ">A", "A>B", "A>C")
	tested.Connections[1].Test = &controllerapi.ConnectionTest{
		Value: "{{A}}", Operator: controllerapi.TestContains, Against: "yes",
	}
	tested.Connections[2].Test = &controllerapi.ConnectionTest{
		Value: "{{A}}", Operator: controllerapi.TestContainsNot, Against: "yes",
	}

	testJudgeCases(t, []judgeCase{
		{
			name: "a test chooses", definition: tested, block: "A", state: controllerapi.BlockDone, output: "oh yes",
			held: []string{"B"},
		},
		{
			name: "or the other way", definition: tested, block: "A", state: controllerapi.BlockDone, output: "no",
			held: []string{"C"},
		},
	})
}

func TestJudge_AFalseTestIsNoDeadEnd(t *testing.T) {
	t.Parallel()
	definition := pipelinetest.Connected("AB", ">A", "A>B")
	definition.Connections[1].Test = &controllerapi.ConnectionTest{
		Value: "{{A}}", Operator: controllerapi.TestIs, Against: "go",
	}

	held, deadEnd := Judge(definition, "A", controllerapi.BlockDone, nil, Values{})
	assert.Empty(t, held)
	assert.False(t, deadEnd)
}

func TestValues_Passes(t *testing.T) {
	t.Parallel()

	status := 3
	data := Values{
		Inputs: map[string]string{"mode": " fast\n"},
		Blocks: map[string]Output{
			"A": {
				State: controllerapi.BlockFailed, ExitStatus: &status, Errors: "boom", Log: "both streams",
				Text: `{"verdict": "ship", "score": 9.5, "files": [{"name": "a.go"}], "ok": true, "none": null}`,
			},
			"Text": {State: controllerapi.BlockDone, Text: "not JSON {{input.mode}}"},
			"AI":   {State: controllerapi.BlockFailed, Reason: "boom"},
		},
	}

	for _, tc := range []struct {
		value    string
		operator controllerapi.TestOperator
		against  string
		want     bool
	}{
		{value: "{{input.mode}}", operator: controllerapi.TestIs, against: "fast ", want: true},
		{value: "{{input.mode}}", operator: controllerapi.TestIsNot, against: "fast", want: false},
		{value: "{{AI.status}}", operator: controllerapi.TestIs, against: "failed", want: true},
		{value: "{{A.status}}", operator: controllerapi.TestGreater, against: "2", want: true},
		{value: "{{A.status}}", operator: controllerapi.TestLess, against: "10", want: true},
		{value: "{{A.log}}", operator: controllerapi.TestIs, against: "both streams", want: true},
		{value: "{{A.errors}}", operator: controllerapi.TestContains, against: "oom", want: true},
		{value: "{{A.json.verdict}}", operator: controllerapi.TestIs, against: "ship", want: true},
		{value: "{{A.json.score}}", operator: controllerapi.TestGreater, against: "9.4", want: true},
		{value: "{{A.json.score}}", operator: controllerapi.TestLess, against: "10", want: true},
		{value: "{{A.json.files.0.name}}", operator: controllerapi.TestIs, against: "a.go", want: true},
		{value: "{{A.json.files.1.name}}", operator: controllerapi.TestIs, against: "", want: true},
		{value: "{{A.json.ok}}", operator: controllerapi.TestIs, against: "true", want: true},
		{value: "{{Text.json.verdict}}", operator: controllerapi.TestIs, against: "", want: true},
		{value: "{{Text}}", operator: controllerapi.TestContains, against: "{{input.mode}}", want: true},
		{value: "{{Later}}", operator: controllerapi.TestIs, against: "", want: true},
		{value: "{{A.json.verdict}}", operator: controllerapi.TestGreater, against: "1", want: false},
		{value: "NaN", operator: controllerapi.TestLess, against: "1", want: false},
	} {
		t.Run(tc.value+" "+string(tc.operator)+" "+tc.against, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, data.passes(&controllerapi.ConnectionTest{
				Value: tc.value, Operator: tc.operator, Against: tc.against,
			}))
		})
	}
}

func testJudgeCases(t *testing.T, cases []judgeCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			data := Values{Blocks: map[string]Output{tc.block: {State: tc.state, Text: tc.output}}}
			held, deadEnd := Judge(tc.definition, tc.block, tc.state, executed(tc.executions), data)
			assert.Equal(t, tc.held, held)
			assert.Equal(t, tc.deadEnd, deadEnd)
		})
	}
}
