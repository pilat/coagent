package managercontrol

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
)

func TestProjectChat_DetailsMarkOnlyTheLiveChat(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	owner := f.factory.ForManager("owner")
	f.root(t, f.p, nil)
	chat, err := owner.OpenProjectChat(t.Context(), f.p)
	require.NoError(t, err)
	cleared, _, err := f.store.ReplaceRoot(t.Context(), chat, "p", f.p)
	require.NoError(t, err)
	_, err = f.store.MarkSessionKilledWithOutput(t.Context(), cleared.ID, 0)
	require.NoError(t, err)
	rows, err := owner.ListSessions(t.Context())
	require.NoError(t, err)
	ended := make(map[int64]bool)
	for _, row := range rows {
		if row.ID == chat || row.ID == cleared.ID {
			ended[row.ID] = row.ProjectChat
		}
	}
	assert.Equal(t, map[int64]bool{chat: false, cleared.ID: false}, ended)
}

func (b *appTestBackend) OpenProjectChat(ctx context.Context, project int64) (int64, error) {
	return b.sessions.OpenProjectChat(ctx, sessionstore.RootCreate{
		ProjectID: project, Name: "p", WorkDir: "/p", Model: "model",
	})
}

func TestOpenProjectChat_IsTheOperatorsAndNoAppWritesIntoIt(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	owner := f.factory.ForManager("owner")
	_, err := owner.OpenProjectChat(t.Context(), f.p)
	require.ErrorContains(t, err, "no project at")

	plain := f.root(t, f.p, nil)
	chat, err := owner.OpenProjectChat(t.Context(), f.p+"/")
	require.NoError(t, err)
	assert.NotEqual(t, plain, chat)

	want := map[int64]bool{plain: false, chat: true}
	sessions, err := owner.ListSessions(t.Context())
	require.NoError(t, err)
	listed := make(map[int64]bool)
	for _, session := range sessions {
		listed[session.ID] = session.ProjectChat
	}
	assert.Equal(t, want, listed)
	control, ok := owner.(controllerapi.ChatFocusController)
	require.True(t, ok)
	_, err = control.SetOrchestrator(t.Context(), "", chat, true)
	require.ErrorContains(t, err, "the project's chat works only in its project")
	summaries, err := control.ChatSessions(t.Context(), "")
	require.NoError(t, err)
	listed = make(map[int64]bool)
	for _, summary := range summaries {
		listed[summary.ID] = summary.ProjectChat
	}
	assert.Equal(t, want, listed)

	for _, projects := range [][]string{nil, {f.p}} {
		app := f.control(t, projects)
		refused := fmt.Sprintf("session #%d is the project's chat; an app cannot send to it", chat)
		require.EqualError(t, app.SendSessionMessage(t.Context(), controllerapi.SessionMessageData{
			SessionID: chat, Message: "save this pipeline",
		}), refused)
		_, err := app.UploadFile(t.Context(), chat, "x", nil)
		require.EqualError(t, err, refused)
	}
	assert.Empty(t, f.backend.calls)
}
