package runstore

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
	"github.com/pilat/coagent/internal/schedule"
)

func runProtocolDefinition(f *fixture, pick choose, definition controllerapi.Pipeline) *protocol {
	f.t.Helper()
	p := startProtocol(f, pick, definition)
	if len(definition.Blocks) > 1 && definition.Blocks[1].Group != nil {
		newGroupProtocol(p, 1+pick(3)).drive()
		return p
	}

	p.command("start", nil, "", func() error { return nil })
	p.drive()
	return p
}

func startProtocol(f *fixture, pick choose, definition controllerapi.Pipeline) *protocol {
	f.t.Helper()
	p := protocolForDefinition(definition)
	p.fixture, p.pick = f, pick
	p.definition.Name = fmt.Sprintf("P%d", f.count(`SELECT COUNT(*) FROM pipelines`))
	progress, err := f.store.StartRun(f.t.Context(), Launch{PipelineID: f.save(p.definition).ID})
	require.NoError(f.t, err)
	p.run = progress.RunID
	return p
}

func TestRunProtocol_ReviewSeedNamesTheReportedLoop(t *testing.T) {
	t.Parallel()
	want := pipelinetest.Connected("ABC", ">A", "A>B", "A>C", "B!B/1", "B!A/1")
	asserted := generatePipeline(protocolChoices(outerLoopRegressionTrace()))
	require.Equal(t, want, asserted)
}

func generatePipeline(pick choose) controllerapi.Pipeline {
	nested := pipelinetest.Connected("ABCDE", ">A", "A>B", "B>C", "C!B/2", "C>D", "D!A/2", "D>E", "A>E")
	switch pick(3) {
	case 0:
		return nested
	case 2:
		return pipelinetest.Connected("ILPF", ">I", "I>L", "L>P", "L!F/3", "F>L")
	}
	for range 20 {
		definition := randomPipeline(pick)
		if len(pipeline.Validate(definition,
			func(string, string) error { return nil }, func(string) error { return nil }, schedule.Check)) == 0 {
			return definition
		}
	}
	return nested
}

func randomPipeline(pick choose) controllerapi.Pipeline {
	outcomes := []controllerapi.ConnectionOutcome{
		controllerapi.OnSuccess,
		controllerapi.OnFailure,
		controllerapi.OnAlways,
	}
	size := 2 + pick(7)
	if size > 6 {
		return groupProtocolPipeline(pick(2) == 0)
	}

	definition := pipelinetest.Connected("ABCDEF"[:size], ">A")
	name := func(at int) string { return definition.Blocks[at].Name }
	connect := func(from string, to, limit int) {
		connection := controllerapi.Connection{From: from, To: name(to), On: outcomes[pick(3)], Limit: limit}
		if from == "" {
			connection.On = controllerapi.OnSuccess
			connection.Limit = 0
		} else if pick(4) == 0 {
			connection.Test = []*controllerapi.ConnectionTest{
				{Value: "{{" + from + "}}", Operator: controllerapi.TestContains, Against: "yes"},
				{Value: "{{" + from + "}}", Operator: controllerapi.TestContainsNot, Against: "yes"},
				{Value: "{{" + from + ".json.n}}", Operator: controllerapi.TestGreater, Against: "0"},
			}[pick(3)]
		}
		definition.Connections = append(definition.Connections, connection)
	}
	for at := 1; at < size; at++ {
		if source := pick(at + 1); source == at {
			connect("", at, 0)
		} else {
			connect(name(source), at, pick(3))
		}
	}
	for range pick(3) {
		to := 1 + pick(size-1)
		connect(name(pick(to)), to, 0)
	}
	for range pick(3) {
		from := pick(size)
		to := pick(from + 1)
		limit := 1 + pick(2)
		connect(name(from), to, returnLimit(definition, name(from), name(to), limit))
	}
	return definition
}

func groupProtocolPipeline(goOn bool) controllerapi.Pipeline {
	definition := pipelinetest.Connected("AER", ">A", "A>E", "E>A/1", "E*R")
	definition.Blocks[1] = controllerapi.Block{
		Name: "E", Kind: controllerapi.BlockKindGroup,
		Group: &controllerapi.GroupSettings{
			ForEach:     &controllerapi.ForEach{List: "{{A}}", GoOn: goOn},
			Blocks:      []controllerapi.Block{{Name: "L", Kind: controllerapi.BlockKindBash, Script: "lint"}},
			Connections: []controllerapi.Connection{{To: "L"}},
		},
	}
	return definition
}

func returnLimit(definition controllerapi.Pipeline, from, to string, drawn int) int {
	for _, connection := range definition.Connections {
		if connection.From == to && connection.To == from && connection.Limit > 0 {
			return 0
		}
	}
	return drawn
}

func repairProtocolTrace() []byte {
	trace := []byte{2}
	for _, outcome := range []byte{0, 1, 0, 0, 0} {
		trace = append(trace, 3, 0, outcome, 1, 0)
	}
	return append(trace, 0)
}
