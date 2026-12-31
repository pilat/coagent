package pipeline

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
)

func TestValidate_RefusedBlockNamesStayDistinct(t *testing.T) {
	t.Parallel()
	first := strings.Repeat("a", 40) + "b"
	second := strings.Repeat("a", 40) + "c"
	definition := controllerapi.Pipeline{
		Name:        "Names",
		Blocks:      []controllerapi.Block{validationPlain(first), validationPlain(second)},
		Connections: []controllerapi.Connection{{To: first}, {To: second}},
	}
	problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)
	require.Len(t, problems, 2)
	assert.Equal(t, first, problems[0].Block)
	assert.Equal(t, second, problems[1].Block)
}

func TestProblems_NameCutsPreserveRuneBoundaries(t *testing.T) {
	t.Parallel()
	for _, name := range []string{strings.Repeat("a", 2000), strings.Repeat("界", 667)} {
		v := &validator{}
		v.reportConnection(controllerapi.Connection{From: name, To: name}, "%s", name)
		for _, field := range []string{v.problems[0].Block, v.problems[0].ConnectionTo, v.problems[0].Text} {
			assert.True(t, utf8.ValidString(field))
			if len(name) <= 2000 {
				assert.Equal(t, name, field)
			} else {
				assert.Equal(t, strings.Repeat("界", 666)+"…", field)
			}
		}
	}
}
