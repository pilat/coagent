package managercontrol

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
)

type stubBackend struct {
	Backend
	Store
	sendErr       error
	workDir       string
	sentProjectID int64
	sentPrompt    string
	sentAttrs     map[string]any
	session       *sessionwire.SessionRecord
}

func (f *stubBackend) CreateSession(
	_ context.Context, projectID int64, prompt, _ string, attrs map[string]any,
) (int64, error) {
	f.sentProjectID = projectID
	f.sentPrompt = prompt
	f.sentAttrs = attrs
	if f.sendErr != nil {
		return 0, f.sendErr
	}

	return 77, nil
}

func (f *stubBackend) GetOrCreateProject(_ context.Context, workDir string) (int64, error) {
	f.workDir = workDir

	return 9, nil
}

func (f *stubBackend) SendToSessionResolved(context.Context, int64, string, string, []string) (int64, error) {
	return 0, nil
}

func (f *stubBackend) GetSession(context.Context, int64) (*sessionwire.SessionRecord, error) {
	return f.session, nil
}

func (f *stubBackend) SetModel(context.Context, int64, string, string) error { return nil }

func (f *stubBackend) HasActiveLoop(int64) bool { return false }

func (f *stubBackend) NotifySession(int64, sessionevent.Notification) {}

func stubSessionService(t *testing.T, backend *stubBackend) *service {
	t.Helper()

	return &service{backend: backend, store: backend, environments: environment.New(nil, nil)}
}

func TestCreateSession_HandsTheRootToTheBackend(t *testing.T) {
	backend := &stubBackend{}
	s := stubSessionService(t, backend)
	data := controllerapi.SessionCreateData{
		WorkDir: t.TempDir(), Attributes: map[string]any{"channel": "telegram"},
	}
	id, err := s.createSession(t.Context(), "telegram", data)
	require.NoError(t, err)
	assert.Equal(t, int64(77), id)
	assert.Equal(t, int64(9), backend.sentProjectID)
	assert.Equal(t, data.WorkDir, backend.workDir)
	assert.Empty(t, backend.sentPrompt)
	assert.NotContains(t, backend.sentAttrs, "manager_id")
	assert.Equal(t, "telegram", backend.sentAttrs["channel"])
	assert.NotContains(t, backend.sentAttrs, "repo_root")
	assert.NotContains(t, data.Attributes, "manager_id")
	backend.sendErr = errors.New("create manager root: database is locked")
	id, err = s.createSession(t.Context(), "telegram", data)
	require.EqualError(t, err, "create manager root: database is locked")
	assert.Zero(t, id)
}

func TestCreateSession_RejectsCallerSuppliedRepoRoot(t *testing.T) {
	backend := &stubBackend{}
	s := stubSessionService(t, backend)
	_, err := s.createSession(t.Context(), "telegram", controllerapi.SessionCreateData{
		WorkDir: t.TempDir(), Attributes: map[string]any{"repo_root": "/elsewhere"},
	})
	require.EqualError(t, err, "repo_root attribute is reserved")
	assert.Nil(t, backend.sentAttrs)
}
