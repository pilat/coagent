package pipelinestore

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestRunProtocolModel_CommandsWithoutSessions(t *testing.T) {
	t.Parallel()
	scripts := map[controllerapi.BlockKind]string{
		controllerapi.BlockKindBash:       "true",
		controllerapi.BlockKindPython:     "pass",
		controllerapi.BlockKindJavaScript: "void 0",
	}
	for _, kind := range []controllerapi.BlockKind{
		controllerapi.BlockKindBash, controllerapi.BlockKindPython, controllerapi.BlockKindJavaScript,
	} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.withoutSync()
			pick := protocolChoices(loopAndJoinTrace())
			definition := generatePipeline(pick)
			for i := 1; i < len(definition.Blocks); i += 2 {
				definition.Blocks[i].Kind = kind
				definition.Blocks[i].AI = nil
				definition.Blocks[i].Script = scripts[kind]
			}
			p := runProtocolDefinition(f, pick, definition)
			require.Equal(t, 2, p.taken, "the command trace takes both ways back")
			require.Equal(t, 1, p.joins, "the command trace starts its join")
			var commands, sessions int
			require.NoError(t, f.db.QueryRowContext(t.Context(),
				`SELECT SUM(session_id IS NULL), SUM(session_id IS NOT NULL)
				FROM run_blocks WHERE run_id = ? AND state <> 'skipped'`, p.run).Scan(&commands, &sessions))
			require.Positive(t, commands, "commands have real executions without sessions")
			require.Positive(t, sessions, "AI blocks retain their session executions")
		})
	}
}
