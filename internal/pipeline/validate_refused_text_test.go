package pipeline

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValidate_RefusedMessagesAndValuesSkipReferences(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		message bool
		count   int
		want    string
	}{
		{name: "message size", message: true, count: 2000, want: "The message takes"},
		{name: "message references", message: true, count: 21, want: "The message names 21 values"},
		{name: "test value size", count: 2000, want: "A side of a test takes"},
		{name: "test value references", count: 21, want: "The test after A names 21 values"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := pipelinetest.Connected("AB", ">A", "A>B")
			text := strings.Repeat("{{Missing}}", test.count)
			if test.message {
				definition.Blocks[1].AI.Message = text
			} else {
				definition.Connections[1].Test = &controllerapi.ConnectionTest{
					Value: text, Operator: controllerapi.TestIs, Against: "done",
				}
			}

			problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)
			require.Len(t, problems, 1)
			assert.Contains(t, problems[0].Text, test.want)
		})
	}
}
