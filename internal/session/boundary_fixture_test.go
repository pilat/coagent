package session

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/sessionprompt"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

func newBoundaryFixture(t *testing.T, previous []llmwire.Message) (*sql.DB, *sessionstore.Store, *Session) {
	t.Helper()
	db, store, id := newAttachmentsStore(t)
	var rows []*transcript.Message
	for i := range previous {
		row, err := storedMessage(&previous[i])
		require.NoError(t, err)
		rows = append(rows, row)
	}
	_, err := store.Commit(t.Context(), sessionwire.Commit{SessionID: id, Messages: rows})
	require.NoError(t, err)
	record, err := store.GetSession(t.Context(), id)
	require.NoError(t, err)
	prompt := sessionprompt.NewBuilder("stable", "")
	prompt.Todos = todo.New()
	protocol := newProtocolSessionStore(t, store, id)
	s, err := New(t.Context(), Input{
		Record:        record,
		Model:         &loopScriptLLM{responses: []*llmwire.Response{textResponse("done"), textResponse("confirmed")}},
		ModelFacts:    ModelFacts{ID: record.Model},
		Loader:        loader.New(),
		Registry:      tool.NewRegistry(),
		Prompt:        prompt,
		Store:         protocol,
		OutputEnabled: true,
	})
	require.NoError(t, err)
	return db, store, s
}
