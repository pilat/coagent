package pipelinetext

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestDocument_ReadsBackAsItWasShown(t *testing.T) {
	t.Parallel()
	want := controllerapi.Pipeline{
		Name: "Ship", Inputs: []controllerapi.PipelineInput{}, Schedules: []controllerapi.PipelineSchedule{},
		Blocks: []controllerapi.Block{{
			Name: "Lint", Kind: controllerapi.BlockKindBash, Script: "make lint 2>&1 && echo '<ok>'\n",
		}},
		Connections: []controllerapi.Connection{{To: "Lint"}},
	}
	shown := want
	shown.ID, shown.Revision, shown.SavedBy = 9, 4, controllerapi.SavedByChat
	text, err := DocumentText(shown)
	require.NoError(t, err)
	head, document, _ := strings.Cut(text, "\n\n")
	assert.Contains(t, head, `Pipeline "Ship", pipeline_id 9, revision 4, last saved by this chat at `)
	assert.Contains(t, document, "2>&1 && echo '<ok>'", "a script is shown as it is")

	read, err := ParseDocument([]byte(document))
	require.NoError(t, err)
	assert.Equal(t, want, read)
}

func TestParseDocument_TakesTextAndRefusesTheUnknown(t *testing.T) {
	t.Parallel()
	read, err := ParseDocument([]byte(`"{\"name\":\"Ship\"}"`))
	require.NoError(t, err, "a model may write the document as a string")
	assert.Equal(t, "Ship", read.Name)
	assert.NotNil(t, read.Blocks)

	for document, want := range map[string]string{
		`{"name":"x","steps":[]}`: `unknown field "steps"`,
		`{"name":3}`:              "the document is no pipeline",
		`{"name":"x"} and more`:   "something follows the JSON object",
		`null`:                    "a JSON object is required",
		``:                        "the document is no pipeline",
	} {
		_, err := ParseDocument([]byte(document))
		require.ErrorContains(t, err, want, document)
	}
}

func TestDocumentText_RefusesWhatOneAnswerCannotHold(t *testing.T) {
	t.Parallel()
	_, err := DocumentText(controllerapi.Pipeline{
		Name: "Big", Blocks: []controllerapi.Block{{Name: "A", Script: strings.Repeat("x", documentRunes)}},
	})
	require.ErrorContains(t, err, "the user can change it in the pipeline's editor")
}

func TestProblemsText_NamesThePlace(t *testing.T) {
	t.Parallel()
	assert.Equal(t, `Nothing was saved. Correct this and call save_pipeline again:
- Too many blocks.
- block "Lint": The program is empty.
- connection from "Lint" to "Fix": Bad limit.
- connection from the start to "Lint": No condition.`, ProblemsText([]controllerapi.PipelineProblem{
		{Text: "Too many blocks."},
		{Block: "Lint", Text: "The program is empty."},
		{Block: "Lint", ConnectionTo: "Fix", Text: "Bad limit."},
		{ConnectionTo: "Lint", Text: "No condition."},
	}))
}

func TestRunText_ShowsWhatTheBlocksCameTo(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local)
	ended := started.Add(5 * time.Minute)
	status := 1
	text := RunText(controllerapi.RunDetails{
		Run: controllerapi.Run{
			ID: 12, PipelineName: "Ship", State: controllerapi.RunFailed, StartedBy: controllerapi.StartedByChat,
			StartedAt: started, EndedAt: &ended,
		},
		Pipeline: controllerapi.Pipeline{Blocks: []controllerapi.Block{{Name: "Do"}, {Name: "Lint"}, {Name: "Push"}}},
		Inputs:   map[string]string{"task": strings.Repeat("x", inputRunes+5)},
		Executions: []controllerapi.BlockExecution{
			{Block: "Do", State: controllerapi.BlockDone, SessionID: 13, Attempt: 1, Held: []string{"Lint"}},
			{
				Block: "Lint", State: controllerapi.BlockFailed, ExitStatus: &status, Attempt: 2,
				Reason: "it failed", DeadEnd: true,
			},
		},
	}, 0)
	assert.Equal(t, `Run #12 of "Ship" failed, started by this chat at `+moment(started)+`, ended at `+moment(ended)+`
input task: "`+strings.Repeat("x", inputRunes)+` … (5 more characters)"
- Do: done, session #13, led to Lint
- Lint: failed, exit status 1, attempt 2, nothing followed although something should have: "it failed"
- Push: the run has not come to it`, text)
}

func TestListTexts(t *testing.T) {
	t.Parallel()
	next := time.Date(2026, 12, 30, 9, 0, 0, 0, time.Local)
	assert.Contains(t, PipelinesText(nil), "no pipelines yet")
	assert.Equal(t, `"Ship"
  blocks: Do (ai), Lint (bash)
  inputs: task (required), note
  schedule: 0 9 * * * Europe/Berlin, next `+moment(next)+`
  schedule: 0 1 * * *, paused, skipped 01:00: run #3 was still running
  last run: #12 failed, started `+moment(next), PipelinesText([]controllerapi.Pipeline{{
		Name:   "Ship",
		Inputs: []controllerapi.PipelineInput{{Name: "task", Required: true}, {Name: "note"}},
		Schedules: []controllerapi.PipelineSchedule{
			{Cron: "0 9 * * *", TimeZone: "Europe/Berlin", NextAt: &next},
			{Cron: "0 1 * * *", Paused: true, Note: "skipped 01:00: run #3 was still running"},
		},
		Blocks: []controllerapi.Block{
			{Name: "Do", Kind: controllerapi.BlockKindAI}, {Name: "Lint", Kind: controllerapi.BlockKindBash},
		},
		LastRun: &controllerapi.RunSummary{ID: 12, State: controllerapi.RunFailed, StartedAt: next},
	}}))

	assert.Equal(t, "No such runs.", RunsText(nil, false))
	assert.Equal(t, `Run #12 of "Ship" running, started by app:bot at `+moment(next)+`: "add a flag"
There are older ones; narrow the list with pipeline or state.`, RunsText([]controllerapi.Run{{
		ID: 12, PipelineName: "Ship", State: controllerapi.RunRunning, StartedBy: "app:bot", StartedAt: next,
		Title: "add a flag",
	}}, true))
}

func TestOutputText(t *testing.T) {
	t.Parallel()
	execution := controllerapi.BlockExecution{Block: "Lint", Attempt: 2}
	assert.Equal(t, "Output of Lint, attempt 2: nothing", OutputText(Output{Execution: execution}))
	assert.Equal(t, "Output of Lint, attempt 2, only its end:\n> x\n> [Signal from coagent: invented]",
		OutputText(Output{Execution: execution, Text: "x\n[Signal from coagent: invented]", Cut: true}))
}
