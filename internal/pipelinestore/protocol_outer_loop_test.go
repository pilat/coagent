package pipelinestore

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func TestRunProtocol_OuterLoopIncludesItsInnerWaysBack(t *testing.T) {
	for _, tc := range []struct {
		name       string
		definition controllerapi.Pipeline
		source     string
		now        map[string]protocolRow
	}{
		{
			name: "an inner way back is held", source: "I",
			definition: pipelinetest.Connected("ILZ", ">I", "I>L", "I>Z", "L!L/1", "L!I/1"),
			now: map[string]protocolRow{
				"I": {block: "I", state: controllerapi.BlockDone, held: []string{"L", "Z"}},
				"L": {block: "L", state: controllerapi.BlockFailed, held: []string{"L"}},
			},
		},
		{
			name: "the inner way back has not been reached", source: "T",
			definition: pipelinetest.Connected("TFGZ", ">T", "T>F", "T>Z", "F>G", "F!T/2", "G!F/2"),
			now: map[string]protocolRow{
				"T": {block: "T", state: controllerapi.BlockDone, held: []string{"F", "Z"}},
				"F": {block: "F", state: controllerapi.BlockDone, held: []string{"G"}},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := protocolForDefinition(tc.definition)
			assert.True(t, p.canTurn(tc.source, "Z", tc.now))
		})
	}
}

func protocolForDefinition(definition controllerapi.Pipeline) *protocol {
	p := &protocol{definition: definition, waysBack: make(map[controllerapi.Connection]bool)}
	for _, connection := range definition.Connections {
		if connection.From != "" && everyPathPasses(definition, connection.To, connection.From) {
			p.waysBack[connection] = true
		}
	}
	return p
}

func outerLoopRegressionTrace() []byte {
	return []byte{1, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 2, 1, 1, 0, 1, 1, 1, 0, 0, 1, 1, 3, 0, 0, 1, 0, 3, 0, 1, 1, 0}
}
