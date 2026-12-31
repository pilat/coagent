package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestValues_JSONKeepsLiteralHTMLCharactersInsideItsFrame(t *testing.T) {
	values := Values{Blocks: map[string]Output{
		"A": {State: controllerapi.BlockDone, Text: `{"tags":["R&D","<tag>","</block_output>"]}`},
	}}
	assert.True(t, values.passes(&controllerapi.ConnectionTest{
		Value: "{{A.json.tags}}", Operator: controllerapi.TestContains, Against: "R&D",
	}))
	assert.Equal(t, outputDataLine+"<block_output block=\"A\" part=\"json.tags\">\n"+
		`["R&D","<tag>","< /block_output>"]`+"\n</block_output>", values.Message("{{A.json.tags}}"))
}
