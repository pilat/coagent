package pipeline

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
)

func TestValidate_CircleProblemKeepsEveryNameAndItsAdvice(t *testing.T) {
	t.Parallel()
	names := make([]string, 30)
	definition := controllerapi.Pipeline{Name: "Many entries"}
	for i := range names {
		names[i] = fmt.Sprintf("Block%02d%s", i, strings.Repeat("x", 33))
		definition.Blocks = append(definition.Blocks, validationPlain(names[i]))
	}

	for i, name := range names {
		definition.Connections = append(definition.Connections, controllerapi.Connection{
			From: name, To: names[(i+1)%len(names)], Limit: 1,
		})
	}

	definition.Connections = append(definition.Connections,
		controllerapi.Connection{To: names[0]}, controllerapi.Connection{To: names[15]})
	want := strings.Join(names[:29], ", ") + " and " + names[29] +
		" lead back to each other, but a run can come in at more than one of them. " +
		"Let the way back lead to the one block that every path to the others passes."
	require.Greater(t, len(want), 200)
	require.LessOrEqual(t, len(want), 2000)
	problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)
	require.Len(t, problems, 1)
	assert.Equal(t, controllerapi.PipelineProblem{Block: names[0], Text: want}, problems[0])
}
