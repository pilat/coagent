package pipeline

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValidate_ModelRefusalsStayBounded(t *testing.T) {
	t.Parallel()
	models := []config.ModelEntry{{ID: "known", EffortLevels: []string{"low", "high"}}}
	for _, test := range []struct {
		name   string
		model  string
		effort string
	}{
		{name: "unknown model", model: strings.Repeat("m", 100*1024)},
		{name: "refused effort", model: "known", effort: strings.Repeat("e", 100*1024)},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := pipelinetest.Connected("A", ">A")
			definition.Blocks[0].AI.Model, definition.Blocks[0].AI.Effort = test.model, test.effort
			problems := Validate(definition, func(model, effort string) error {
				_, err := config.ResolveReasoningLevel(models, model, effort)
				return err
			}, config.CheckBoxImage, anyModel)
			require.Len(t, problems, 1)
			assert.LessOrEqual(t, problemBytes(problems), 3*(2000+3))
			assert.True(t, strings.HasSuffix(problems[0].Text, "…"))
		})
	}
}

func TestValidate_OrdinaryModelRefusalsStayWhole(t *testing.T) {
	t.Parallel()
	model := "accounts/team/models/meta-llama-3-1-405b-instruct-turbo"
	models := []config.ModelEntry{
		{
			ID:           model,
			EffortLevels: config.SortEfforts([]string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}),
		},
	}
	for _, test := range []struct {
		name   string
		model  string
		effort string
	}{
		{name: "unknown model", model: model + "-missing"},
		{name: "refused effort", model: model, effort: "unsupported"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := pipelinetest.Connected("A", ">A")
			definition.Blocks[0].AI.Model, definition.Blocks[0].AI.Effort = test.model, test.effort
			check := func(model, effort string) error {
				_, err := config.ResolveReasoningLevel(models, model, effort)
				return err
			}
			err := check(test.model, test.effort)
			require.Error(t, err)
			want := err.Error() + "."
			require.LessOrEqual(t, len(want), 2000)
			problems := Validate(definition, check, config.CheckBoxImage, anyModel)
			require.Len(t, problems, 1)
			assert.Equal(t, want, problems[0].Text)
			t.Logf("complete refusal: %d bytes", len(want))
		})
	}
}
