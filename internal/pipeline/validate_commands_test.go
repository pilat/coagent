package pipeline

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValidate_Commands(t *testing.T) {
	t.Parallel()

	definition := pipelinetest.Connected("ABCDEF", ">A", ">B", ">C", ">D", ">E", ">F")
	definition.Blocks[0].Script = "true"
	for i, block := range []controllerapi.Block{
		{Name: "B", Kind: controllerapi.BlockKindPython, AI: &controllerapi.AISettings{}, Script: " "},
		{Name: "C", Kind: "perl"},
		{Name: "D", Kind: controllerapi.BlockKindBash, Script: strings.Repeat("x", maxScriptBytes+1)},
		{Name: "E", Kind: controllerapi.BlockKindJavaScript, Script: "a\x00b"},
		{Name: "F", Kind: controllerapi.BlockKindBash, Script: "echo {{Nothing}} ${{ A }}"},
	} {
		definition.Blocks[i+1] = block
	}

	assert.Equal(t, []controllerapi.PipelineProblem{
		{Block: "A", Text: "An AI block has no program."},
		{Block: "B", Text: "Only an AI block has settings for a model."},
		{Block: "B", Text: "The program is empty."},
		{Block: "C", Text: `There is no kind of block called "perl".`},
		{Block: "D", Text: "The program takes 65537 bytes; at most 65536 fit."},
		{Block: "E", Text: "The program contains a NUL byte."},
	}, Validate(definition, anyModel, config.CheckBoxImage, anyModel), "braces in a script mean nothing")
}
