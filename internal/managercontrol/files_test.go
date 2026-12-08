package managercontrol

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionevent"
)

func TestUploadFile_RejectsAnUnboundManager(t *testing.T) {
	t.Parallel()

	f := newAppFixture(t)
	id := f.root(t, f.p, nil)
	control := f.factory.ForManager("")

	path, err := control.UploadFile(t.Context(), id, "report.pdf", []byte("report"))

	require.EqualError(t, err, "controller has no manager identity")
	assert.Empty(t, path)
	assert.Empty(t, f.backend.calls)
}

func TestAppUploadFile_FollowsSendAuthority(t *testing.T) {
	t.Parallel()

	f := newAppFixture(t)
	in := f.root(t, f.p, nil)
	out := f.root(t, f.q, nil)
	on := f.root(t, f.p, map[string]any{controllerapi.SessionAttributeOrchestrator: true})
	old := f.root(t, f.p, nil)

	next, _, err := f.store.ReplaceRoot(t.Context(), old, "p", f.p)

	require.NoError(t, err)

	_, err = f.store.SetOrchestrator(t.Context(), next.ID, true)

	require.NoError(t, err)

	app := f.control(t, []string{f.p})

	for _, test := range []struct {
		id   int64
		want string
	}{
		{id: out, want: fmt.Sprintf("session %d not found", out)},
		{id: 99999, want: "session 99999 not found"},
		{id: on, want: fmt.Sprintf("orchestrator mode is on for session #%d; a project-scoped app cannot send to it", on)},
		{id: old, want: fmt.Sprintf("orchestrator mode is on for session #%d; a project-scoped app cannot send to it", next.ID)},
	} {
		path, err := app.UploadFile(t.Context(), test.id, "report.pdf", []byte("report"))

		require.EqualError(t, err, test.want)
		assert.Empty(t, path)

		err = app.SendSessionMessage(
			t.Context(),
			controllerapi.SessionMessageData{SessionID: test.id, Message: "hello"},
		)

		require.EqualError(t, err, test.want)
	}

	assert.Empty(t, f.backend.calls)

	path, err := app.UploadFile(t.Context(), in, "report.pdf", []byte("report"))

	require.NoError(t, err)
	assert.Equal(t, "/uploaded/report.pdf", path)

	_, err = f.control(t, nil).UploadFile(t.Context(), old, "image.png", []byte("image"))

	require.NoError(t, err)
	assert.Equal(t, []appBackendCall{
		{verb: "upload", id: in, text: "report.pdf", key: "report"},
		{verb: "upload", id: old, text: "image.png", key: "image"},
	}, f.backend.calls)
}

func TestSendSessionMessage_FileOnlyInputRaisesAHint(t *testing.T) {
	t.Parallel()

	f := newAppFixture(t)
	id := f.root(t, f.p, nil)

	err := f.factory.ForManager("operator").SendSessionMessage(t.Context(), controllerapi.SessionMessageData{
		SessionID: id, FilePaths: []string{"/uploaded/report.pdf", "/uploaded/second.pdf"},
	})

	require.NoError(t, err)
	require.Len(t, f.backend.notifications, 1)

	event := f.backend.notifications[0]

	assert.Equal(t, id+1, event.SessionID)
	assert.Equal(t, sessionevent.NotifyInputReceived, event.Notification.Type)
	assert.Equal(t, "report.pdf", event.Notification.Message)
	assert.Equal(t, "user", event.Notification.Source)
	require.NoError(t, event.Notification.Validate())
}
