package sessionstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestProjectChat_IsOneLiveRootPerProject(t *testing.T) {
	store, _, project := newTestStore(t)
	other, err := store.GetOrCreateProject(t.Context(), "/other")
	require.NoError(t, err)
	plain := chatTestRoot(t, store, project)
	open := func(project int64) int64 {
		id, err := store.OpenProjectChat(t.Context(), RootCreate{
			ProjectID: project, Name: "p", WorkDir: "/project", Model: "model",
		})
		require.NoError(t, err)
		return id
	}
	requireChat := func(id, project int64) {
		t.Helper()
		found, chat, err := store.ChatProject(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, project != 0, chat)
		assert.Equal(t, project, found.ID)
	}

	type opening struct {
		id  int64
		err error
	}
	concurrent := make(chan opening, 2)
	for range 2 {
		go func() {
			id, err := store.OpenProjectChat(t.Context(), RootCreate{
				ProjectID: project, Name: "p", WorkDir: "/project", Model: "model",
			})
			concurrent <- opening{id: id, err: err}
		}()
	}
	a, b := <-concurrent, <-concurrent
	require.NoError(t, a.err)
	require.NoError(t, b.err)
	require.Equal(t, a.id, b.id)
	first := a.id
	assert.Equal(t, first, open(project), "a live chat is opened again")
	requireChat(first, project)
	requireChat(plain.ID, 0)
	requireChat(open(other), other)

	cleared, _, err := store.ReplaceRoot(t.Context(), first, "p", "/project")
	require.NoError(t, err)
	requireChat(cleared.ID, project)
	requireChat(first, 0)
	assert.Equal(t, cleared.ID, open(project), "a clear keeps the chat")
	_, _, err = store.ReplaceRoot(t.Context(), plain.ID, "p", "/project")
	require.NoError(t, err)
	requireChat(cleared.ID, project)

	sessions, err := store.ChatSessions(t.Context())
	require.NoError(t, err)
	for _, session := range sessions {
		_, chat, err := store.ChatProject(t.Context(), session.ID)
		require.NoError(t, err)
		assert.Equal(t, chat, session.ProjectChat)
	}

	_, err = store.MarkSessionKilledWithOutput(t.Context(), cleared.ID, 0)
	require.NoError(t, err)
	requireChat(cleared.ID, 0)
	assert.NotEqual(t, cleared.ID, open(project), "a killed chat is replaced when it is opened again")
}

func TestProjectChat_TerminatingRootHasNoChatAuthority(t *testing.T) {
	store, _, project := newTestStore(t)
	id, err := store.OpenProjectChat(t.Context(), RootCreate{
		ProjectID: project, Name: "p", WorkDir: "/project", Model: "model",
	})
	require.NoError(t, err)
	require.NoError(t, store.UpdateSessionStatus(t.Context(), id, sessionwire.SessionStatusTerminating))
	_, current, err := store.ChatProject(t.Context(), id)
	require.NoError(t, err)
	require.False(t, current)
}
