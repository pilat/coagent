package pipelinetest

import (
	"strconv"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
)

// Connected returns a pipeline of AI blocks named by letters. A connection is "A>B" on success, "A!B" on failure or
// "A*B" always, with "/2" for a limit; ">A" comes from the start.
func Connected(names string, connections ...string) controllerapi.Pipeline {
	definition := controllerapi.Pipeline{Name: "Test"}
	for _, name := range names {
		definition.Blocks = append(definition.Blocks, controllerapi.Block{
			Name: string(name), Kind: controllerapi.BlockKindAI,
			AI: &controllerapi.AISettings{Message: "do " + string(name)},
		})
	}

	outcomes := map[string]controllerapi.ConnectionOutcome{
		">": controllerapi.OnSuccess, "!": controllerapi.OnFailure, "*": controllerapi.OnAlways,
	}

	for _, text := range connections {
		ends, limit, _ := strings.Cut(text, "/")
		at := strings.IndexAny(ends, ">!*")
		times, _ := strconv.Atoi(limit)
		definition.Connections = append(definition.Connections, controllerapi.Connection{
			From: ends[:at], To: ends[at+1:], On: outcomes[ends[at:at+1]], Limit: times,
		})
	}

	return definition
}
