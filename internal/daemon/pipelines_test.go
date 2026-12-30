package daemon

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

type pipelineRefusal struct {
	name   string
	change func(*controllerapi.Pipeline)
	want   string
}

func TestSavePipeline_ChecksBeforeStoringAndKeepsTheDocumentAcrossRestart(t *testing.T) {
	h := newPipelineHarness(t)
	control := newTestController(h.mgr).ForManager("operator")
	workDir := h.mgr.config.WorkDir

	for _, test := range pipelineRefusals() {
		t.Run(test.name, func(t *testing.T) {
			definition := pipelinetest.Connected("A", ">A")
			test.change(&definition)
			saved, problems, err := control.SavePipeline(h.ctx, workDir, definition)
			require.NoError(t, err)
			assert.Zero(t, saved.ID)
			require.NotEmpty(t, problems)
			assert.Contains(t, problems[0].Text, test.want)
			listed, err := control.ListPipelines(h.ctx, workDir)
			require.NoError(t, err)
			assert.Empty(t, listed)
		})
	}

	saved := savePipelineForRestart(t, h, control)
	assertPipelineAfterRestart(t, h, saved)
}

func newPipelineHarness(t *testing.T) *harness {
	t.Helper()

	return newHarness(t, harnessOptions{
		dbPath:  filepath.Join(t.TempDir(), "documents.db"),
		respond: trivialRespond,
		configure: func(cfg *config.Config) {
			cfg.UnifiedConfig = &config.UnifiedConfig{Models: []config.ModelEntry{
				{ID: "first", EffortLevels: []string{"low", "high"}, DefaultEffort: "low"},
				{ID: "plain"},
			}}
		},
	})
}

func pipelineRefusals() []pipelineRefusal {
	return []pipelineRefusal{
		{name: "image", change: func(p *controllerapi.Pipeline) { p.Image = "--privileged" }, want: "The image"},
		{
			name:   "model",
			change: func(p *controllerapi.Pipeline) { p.Blocks[0].AI.Model = "gone" },
			want:   "unknown model",
		},
		{
			name:   "effort",
			change: func(p *controllerapi.Pipeline) { p.Blocks[0].AI.Effort = "huge" },
			want:   "does not accept reasoning level",
		},
		{name: "plain model", change: func(p *controllerapi.Pipeline) {
			p.Blocks[0].AI.Model, p.Blocks[0].AI.Effort = "plain", "high"
		}, want: "accepts no reasoning level"},
		{name: "references", change: func(p *controllerapi.Pipeline) {
			p.Inputs = []controllerapi.PipelineInput{{Name: "task"}}
			p.Blocks[0].AI.Message = strings.Repeat("{{input.task}}", 21)
		}, want: "names 21 values"},
	}
}

func savePipelineForRestart(t *testing.T, h *harness, control controllerapi.Controller) controllerapi.Pipeline {
	t.Helper()
	definition := pipelinetest.Connected("A", ">A")
	definition.Image = "team/box:stable"
	definition.Blocks[0].AI.Effort = "high"
	definition.Blocks[0].AI.Instructions = "{{A}} $(exit 7) <script>written text</script>"
	saved, problems, err := control.SavePipeline(h.ctx, h.mgr.config.WorkDir, definition)
	require.NoError(t, err)
	require.Empty(t, problems)
	assert.Equal(t, "first", saved.Blocks[0].RunningModel)
	assert.Equal(t, "high", saved.Blocks[0].RunningEffort)
	assert.Nil(t, saved.Blocks[0].Position)
	assert.Zero(t, orchestratorSessionCount(t, h))

	return saved
}

func assertPipelineAfterRestart(t *testing.T, h *harness, saved controllerapi.Pipeline) {
	t.Helper()
	workDir := h.mgr.config.WorkDir
	restarted := h.restart(nil)
	control := newTestController(restarted.mgr).ForManager("operator")
	listed, err := control.ListPipelines(restarted.ctx, workDir)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, saved, listed[0])
	require.NoError(t, control.RemovePipeline(restarted.ctx, saved.ID))
	listed, err = control.ListPipelines(restarted.ctx, workDir)
	require.NoError(t, err)
	assert.Empty(t, listed)
}
