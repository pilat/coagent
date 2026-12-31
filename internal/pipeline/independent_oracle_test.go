package pipeline_test

import (
	"encoding/json"
	"math/rand"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

type oracleFeature struct {
	generated int
	taken     int
}

type oracleTotals struct {
	accepted      int
	rejected      int
	ends          int
	heldBacks     int
	waysBack      oracleFeature
	nested        oracleFeature
	joins         oracleFeature
	unlimitedBack oracleFeature
	tests         oracleFeature
	selfLoops     oracleFeature
}

type oracleEnding func([]pipeline.Execution) (int, controllerapi.BlockState)

func TestNext_AgreesWithTheWrittenRules(t *testing.T) {
	t.Parallel()
	source := rand.New(rand.NewSource(821903))
	totals := oracleTotals{}
	deadline := time.Now().Add(4 * time.Second)
	for totals.accepted < 6000 && time.Now().Before(deadline) {
		document := oracleGenerate(source, totals.accepted+totals.rejected)
		if len(pipeline.Validate(document, oracleCheckName, oracleCheckImage, oracleCheckName)) != 0 {
			totals.rejected++
			continue
		}
		totals.accepted++
		graph := newOracleGraph(document)
		graph.recordGenerated(&totals)
		ending := func(history []pipeline.Execution) (int, controllerapi.BlockState) {
			return oracleRandomEnd(source, history)
		}
		if err := oracleWalk(graph, ending, &totals); err != nil {
			encoded, marshalErr := json.MarshalIndent(document, "", "  ")
			require.NoError(t, marshalErr)
			t.Fatalf("totals=%+v\npipeline=%s\n%s", totals, encoded, err)
		}
	}
	t.Logf("totals=%+v", totals)
	require.GreaterOrEqual(t, totals.accepted, 100)
	oracleRequireCoverage(t, totals)
}

func TestNext_AgreesWithTheWrittenRules_OuterLoops(t *testing.T) {
	for _, test := range []struct {
		name        string
		blocks      string
		connections []string
	}{
		{
			name: "an inner self loop keeps the outer loop open", blocks: "ILZ",
			connections: []string{">I", "I>L", "I>Z", "L!L/1", "L!I/1"},
		},
		{
			name: "an inner latch not yet started keeps the outer loop open", blocks: "TFGZ",
			connections: []string{">T", "T>F", "T>Z", "F>G", "F!T/2", "G!F/2"},
		},
		{
			name: "an always branch outside the loop is not repeated", blocks: "ILZ",
			connections: []string{">I", "I>L", "I*Z", "L!L/1", "L!I/1"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			document := pipelinetest.Connected(test.blocks, test.connections...)
			require.Empty(t, pipeline.Validate(document, oracleCheckName, oracleCheckImage, oracleCheckName))
			graph := newOracleGraph(document)
			totals := oracleTotals{}
			graph.recordGenerated(&totals)
			err := oracleWalk(graph, oracleScriptedEnd, &totals)
			require.NoError(t, err)
			require.Positive(t, totals.waysBack.taken)
			require.Positive(t, totals.nested.taken)
			t.Logf("totals=%+v", totals)
		})
	}
}

func oracleRequireCoverage(t *testing.T, totals oracleTotals) {
	t.Helper()
	for name, feature := range map[string]oracleFeature{
		"ways back": totals.waysBack, "nested loops": totals.nested, "joins": totals.joins,
		"ways back with a limit elsewhere": totals.unlimitedBack,
		"conditions":                       totals.tests, "self loops": totals.selfLoops,
	} {
		require.Positive(t, feature.generated, "%s generated", name)
		require.Positive(t, feature.taken, "%s taken", name)
	}
}

func oracleCheckName(string, string) error { return nil }

func oracleCheckImage(string) error { return nil }
