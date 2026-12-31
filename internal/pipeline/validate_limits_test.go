package pipeline

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestValidate_Limits(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		change func(*controllerapi.Pipeline)
		want   string
	}{
		{name: "thirty blocks", change: func(p *controllerapi.Pipeline) { addBlocks(p, 30) }},
		{name: "thirty one blocks", change: func(p *controllerapi.Pipeline) { addBlocks(p, 31) }, want: "1 to 30 blocks"},
		{name: "twenty inputs", change: func(p *controllerapi.Pipeline) { addInputs(p, 20) }},
		{name: "twenty one inputs", change: func(p *controllerapi.Pipeline) { addInputs(p, 21) }, want: "at most 20 inputs"},
		{name: "forty letter name", change: func(p *controllerapi.Pipeline) { p.Name = strings.Repeat("a", 40) }},
		{name: "forty one letter name", change: func(p *controllerapi.Pipeline) { p.Name = strings.Repeat("a", 41) }, want: "name of a pipeline"},
		{name: "message fits", change: func(p *controllerapi.Pipeline) { p.Blocks[0].AI.Message = strings.Repeat("x", 16384) }},
		{name: "message too long", change: func(p *controllerapi.Pipeline) { p.Blocks[0].AI.Message = strings.Repeat("x", 16385) }, want: "message takes 16385 bytes"},
		{name: "instructions fit", change: func(p *controllerapi.Pipeline) { p.Blocks[0].AI.Instructions = strings.Repeat("x", 16384) }},
		{name: "instructions too long", change: func(p *controllerapi.Pipeline) { p.Blocks[0].AI.Instructions = strings.Repeat("x", 16385) }, want: "instructions take 16385 bytes"},
		{name: "blank message", change: func(p *controllerapi.Pipeline) { p.Blocks[0].AI.Message = " \n\t" }, want: "message is empty"},
		{name: "unknown source", change: func(p *controllerapi.Pipeline) {
			p.Connections = append(p.Connections, controllerapi.Connection{From: "Gone", To: "A"})
		}, want: "comes from \"Gone\""},
		{name: "connection into start", change: func(p *controllerapi.Pipeline) {
			p.Connections = append(p.Connections, controllerapi.Connection{From: "A"})
		}, want: "leads into the start of the run"},
		{name: "negative limit", change: func(p *controllerapi.Pipeline) {
			p.Connections = append(p.Connections, controllerapi.Connection{From: "A", To: "A", Limit: -1})
		}, want: "limit is 1 to 100"},
		{name: "maximum limit", change: func(p *controllerapi.Pipeline) {
			p.Connections = append(p.Connections, controllerapi.Connection{From: "A", To: "A", Limit: 100})
		}},
		{name: "unknown block part", change: func(p *controllerapi.Pipeline) {
			p.Connections = append(p.Connections, controllerapi.Connection{From: "A", To: "A", Limit: 1})
			p.Blocks[0].AI.Message = "{{A.unknown}}"
		}, want: "something else than .errors, .status, .log or .json"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := pipelinetest.Connected("A", ">A")
			test.change(&definition)
			problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)
			if test.want == "" {
				assert.Empty(t, problems)
				return
			}

			assert.Contains(t, fmt.Sprint(problems), test.want)
		})
	}
}

func TestValidate_DocumentAndTestSizes(t *testing.T) {
	t.Parallel()
	for _, size := range []int{131072, 131073} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Parallel()
			definition := pipelinetest.Connected("A", ">A")
			definition.Inputs = []controllerapi.PipelineInput{{Name: "task", Help: "x"}}
			encoded, err := json.Marshal(definition)
			require.NoError(t, err)
			definition.Inputs[0].Help = strings.Repeat("x", size-len(encoded)+1)
			problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)
			if size == 131072 {
				assert.Empty(t, problems)
				return
			}

			require.Len(t, problems, 1)
			assert.Equal(t, "The pipeline takes 131073 bytes; at most 131072 fit.", problems[0].Text)
		})
	}
	for _, size := range []int{16384, 16385} {
		definition := pipelinetest.Connected("AB", ">A", "A>B")
		definition.Connections[1].Test = &controllerapi.ConnectionTest{
			Value: strings.Repeat("x", size), Operator: controllerapi.TestIs, Against: strings.Repeat("x", size),
		}
		problems := Validate(definition, anyModel, config.CheckBoxImage, anyModel)
		if size == 16384 {
			assert.Empty(t, problems)
			continue
		}

		require.Len(t, problems, 1)
		assert.Equal(t, "A", problems[0].Block)
		assert.Equal(t, "B", problems[0].ConnectionTo)
		assert.Equal(t, "A side of a test takes at most 16384 bytes.", problems[0].Text)
	}
}

func addBlocks(definition *controllerapi.Pipeline, count int) {
	definition.Blocks = nil
	definition.Connections = nil
	for i := range count {
		name := fmt.Sprintf("Block%d", i)
		definition.Blocks = append(definition.Blocks, controllerapi.Block{
			Name: name, Kind: controllerapi.BlockKindAI, AI: &controllerapi.AISettings{Message: "work"},
		})
		definition.Connections = append(definition.Connections, controllerapi.Connection{To: name})
	}
}

func addInputs(definition *controllerapi.Pipeline, count int) {
	for i := range count {
		definition.Inputs = append(definition.Inputs, controllerapi.PipelineInput{Name: fmt.Sprintf("Input%d", i)})
	}
}
