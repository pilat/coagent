package session

import (
	"context"
	"strconv"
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

var _ Store = (*boundaryWaitStore)(nil)

type boundaryWaitStore struct {
	Store
	results []sessionwire.Commit
}

func newWaitingBoundaryFixture(t *testing.T, tools ...string) (*sessionstore.Store, *Session, *boundaryWaitStore) {
	t.Helper()
	_, store, id := newAttachmentsStore(t)
	owners := make(map[string]string)
	rows := []*transcript.Message{{Role: llmwire.RoleUser, Content: "finish the waiting work"}}
	for i, toolID := range tools {
		callID := "wait-" + strconv.Itoa(i+1)
		owners[callID] = toolID
		message := asst("", call(callID, toolID))
		row, err := storedMessage(&message)
		require.NoError(t, err)
		rows = append(rows, row)
	}
	status := sessionwire.SessionStatusSuspended
	_, err := store.Commit(t.Context(), sessionwire.Commit{
		SessionID: id, Messages: rows, State: sessionwire.StatePatch{Status: &status},
	})
	require.NoError(t, err)
	record, err := store.GetSession(t.Context(), id)
	require.NoError(t, err)
	commits := &boundaryWaitStore{Store: newProtocolSessionStore(t, store, id)}
	prompt := sessionprompt.NewBuilder("stable", "")
	prompt.Todos = todo.New()
	s, err := New(t.Context(), Input{
		Record: record, Model: &loopScriptLLM{}, ModelFacts: ModelFacts{ID: record.Model},
		Loader: loader.New(), Registry: tool.NewRegistry(), Prompt: prompt, Store: commits,
		ExternalCalls: owners, OutputEnabled: true,
	})
	require.NoError(t, err)
	return store, s, commits
}

func (s *boundaryWaitStore) Commit(ctx context.Context, c sessionwire.Commit) (*sessionwire.CommitResult, error) {
	if len(c.ToolResults) > 0 {
		s.results = append(s.results, c)
	}
	return s.Store.Commit(ctx, c)
}
