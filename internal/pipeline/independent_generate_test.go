package pipeline_test

import (
	"math/rand"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
)

func oracleGenerate(source *rand.Rand, sequence int) controllerapi.Pipeline {
	var document controllerapi.Pipeline
	switch sequence % 8 {
	case 0:
		document = pipelinetest.Connected("ABCD", ">A", "A>B", "A>D", "B!B/1", "B!A/1", "B>C")
	case 1:
		document = pipelinetest.Connected("ABCD", ">A", "A>B", "A>D", "B>C", "B!A/2", "C!B/2")
	case 2:
		document = pipelinetest.Connected("ABCDE", ">A", "A>B", "A>E", "B>C", "B!D/3", "D>B", "E>C")
	case 3:
		document = pipelinetest.Connected("ABCD", ">A", "A>B", "A>C", "B>D", "C>D")
	case 4:
		document = pipelinetest.Connected("ABC", ">A", "A!A/2", "A>B", "B>C")
	case 5:
		document = pipelinetest.Connected("ABCD", ">A", "A>B", "A>C", "B>D", "C>D")
		for i := range document.Connections {
			if document.Connections[i].From != "" {
				document.Connections[i].Test = oracleRandomTest(source)
			}
		}
	default:
		document = oracleRandomDocument(source)
	}
	for i := range document.Blocks {
		kind := []controllerapi.BlockKind{
			controllerapi.BlockKindAI, controllerapi.BlockKindBash,
			controllerapi.BlockKindPython, controllerapi.BlockKindJavaScript,
		}[(sequence+i)%4]
		document.Blocks[i].Kind = kind
		if kind.Command() {
			document.Blocks[i].AI = nil
			document.Blocks[i].Script = "work"
		}
	}
	source.Shuffle(len(document.Blocks), func(i, j int) {
		document.Blocks[i], document.Blocks[j] = document.Blocks[j], document.Blocks[i]
	})
	source.Shuffle(len(document.Connections), func(i, j int) {
		document.Connections[i], document.Connections[j] = document.Connections[j], document.Connections[i]
	})
	return document
}

func oracleRandomDocument(source *rand.Rand) controllerapi.Pipeline {
	count := 3 + source.Intn(5)
	document := controllerapi.Pipeline{Name: "Oracle"}
	for i := range count {
		name := string(rune('A' + i))
		document.Blocks = append(document.Blocks, controllerapi.Block{
			Name: name, Kind: controllerapi.BlockKindAI, AI: &controllerapi.AISettings{Message: "work"},
		})
	}
	pairs := make(map[[2]int]bool)
	add := func(from, to int) {
		pair := [2]int{from, to}
		if pairs[pair] {
			return
		}
		pairs[pair] = true
		document.Connections = append(document.Connections, oracleRandomConnection(source, from, to, count))
	}
	add(count, 0)
	for to := 1; to < count; to++ {
		from := count
		if source.Intn(5) != 0 {
			from = source.Intn(to)
		}
		add(from, to)
	}
	for from := range count {
		for to := range count {
			if source.Intn(5) == 0 {
				add(from, to)
			}
		}
	}
	return document
}

func oracleRandomConnection(source *rand.Rand, from, to, start int) controllerapi.Connection {
	connection := controllerapi.Connection{To: string(rune('A' + to))}
	if from == start {
		return connection
	}
	connection.From = string(rune('A' + from))
	connection.On = []controllerapi.ConnectionOutcome{
		controllerapi.OnSuccess, controllerapi.OnFailure, controllerapi.OnAlways,
	}[source.Intn(3)]
	if (from >= to && source.Intn(4) != 0) || source.Intn(3) == 0 {
		connection.Limit = 1 + source.Intn(2)
	}
	if source.Intn(5) == 0 {
		connection.Test = oracleRandomTest(source)
	}
	return connection
}

func oracleRandomTest(source *rand.Rand) *controllerapi.ConnectionTest {
	value := "no"
	if source.Intn(2) == 0 {
		value = "yes"
	}
	return &controllerapi.ConnectionTest{Value: value, Operator: controllerapi.TestIs, Against: "yes"}
}

func oracleTestPasses(test *controllerapi.ConnectionTest) bool {
	return test == nil || strings.TrimSpace(test.Value) == strings.TrimSpace(test.Against)
}
