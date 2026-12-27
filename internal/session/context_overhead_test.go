package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/sessionprompt"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
)

type failingCommitStore struct {
	Store
	err error
}

func (s *failingCommitStore) Commit(context.Context, sessionwire.Commit) (*sessionwire.CommitResult, error) {
	return nil, s.err
}

// The remembered overhead is adopted only once its commit lands: a failed commit leaves it owed, so the next
// step carries it again, and an unchanged overhead is never rewritten.
func TestContextOverhead_RememberedOnlyAfterACommitLands(t *testing.T) {
	_, store, s := newBoundaryFixture(t, []llmwire.Message{usr("history"), asst("answer")})
	ctx := t.Context()
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	owed := s.changedOverhead(at)
	require.NotNil(t, owed, "a session that never recorded its overhead owes it")
	assert.Positive(t, owed.SystemPrompt)

	s.store = &failingCommitStore{Store: store, err: errors.New("disk full")}
	_, err := s.commit(ctx, sessionwire.Commit{
		SessionID: s.id, State: sessionwire.StatePatch{ContextOverhead: owed},
	})
	require.Error(t, err)
	record, err := store.GetSession(ctx, s.id)
	require.NoError(t, err)
	assert.Nil(t, record.ContextOverhead(), "nothing was written")
	assert.Equal(t, owed, s.changedOverhead(at), "the failed write is carried by the next step")

	s.store = store
	_, err = s.commit(ctx, sessionwire.Commit{
		SessionID: s.id, State: sessionwire.StatePatch{ContextOverhead: owed},
	})
	require.NoError(t, err)
	record, err = store.GetSession(ctx, s.id)
	require.NoError(t, err)
	assert.Equal(t, owed, record.ContextOverhead())
	assert.Nil(t, s.changedOverhead(at.Add(time.Hour)), "an unchanged overhead is not rewritten")

	// A new runner over the same record reloads what was remembered.
	prompt := sessionprompt.NewBuilder("stable", "")
	prompt.Todos = todo.New()
	restarted, err := New(ctx, Input{
		Record:     record,
		Model:      &loopScriptLLM{},
		ModelFacts: ModelFacts{ID: record.Model},
		Loader:     loader.New(),
		Registry:   tool.NewRegistry(),
		Prompt:     prompt,
		Store:      store,
	})
	require.NoError(t, err)

	assert.Nil(t, restarted.changedOverhead(at), "the remembered overhead survives a restart")
}
