package managercontrol

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
)

type boxControlCall struct {
	verb      string
	projectID int64
	workDir   string
	image     string
	withHome  bool
}

type boxControlEnvironment struct {
	environment.Service
	calls []boxControlCall
}

type boxControlBackend struct {
	Backend
	calls []boxControlCall
}

func TestBoxCalls_RejectAnUnregisteredFolderWithoutRegisteringIt(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	control := f.factory.ForManager("operator").(*controller)
	e := &boxControlEnvironment{Service: control.app.environments}
	b := &boxControlBackend{Backend: control.app.backend}
	control.app.environments = e
	control.app.backend = b
	before, err := f.store.ListProjects(t.Context())
	require.NoError(t, err)
	for _, replace := range []bool{false, true} {
		require.ErrorContains(t, control.CreateBox(t.Context(), f.p, "", replace), "no project at")
	}
	require.ErrorContains(t, control.StopBox(t.Context(), f.p, "node:22"), "no project at")
	for _, withHome := range []bool{false, true} {
		require.ErrorContains(t, control.RemoveBox(t.Context(), f.p, "", withHome), "no project at")
	}
	after, err := f.store.ListProjects(t.Context())
	require.NoError(t, err)
	assert.Equal(t, before, after)
	assert.Empty(t, e.calls)
	assert.Empty(t, b.calls)
}

func TestBoxCalls_UseTheRegisteredProjectAndForwardTheirFlags(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	projectID, err := f.store.GetOrCreateProject(t.Context(), f.p)
	require.NoError(t, err)
	control := f.factory.ForManager("operator").(*controller)
	e := &boxControlEnvironment{Service: control.app.environments}
	b := &boxControlBackend{Backend: control.app.backend}
	control.app.environments = e
	control.app.backend = b
	require.NoError(t, control.CreateBox(t.Context(), f.p, "", false))
	require.NoError(t, control.CreateBox(t.Context(), f.p, "", true))
	require.NoError(t, control.StopBox(t.Context(), f.p, "node:22"))
	require.NoError(t, control.RemoveBox(t.Context(), f.p, "", false))
	require.NoError(t, control.RemoveBox(t.Context(), f.p, "", true))
	assert.Equal(t, []boxControlCall{{verb: "create", projectID: projectID, workDir: f.p}}, e.calls)
	assert.Equal(t, []boxControlCall{
		{verb: "replace", projectID: projectID},
		{verb: "stop", projectID: projectID, image: "node:22"},
		{verb: "remove", projectID: projectID},
		{verb: "remove", projectID: projectID, withHome: true},
	}, b.calls)
}

func (e *boxControlEnvironment) CreateBox(_ context.Context, ref environment.BoxRef) error {
	e.calls = append(e.calls, boxControlCall{verb: "create", projectID: ref.ProjectID, workDir: ref.WorkDir})
	return nil
}

func (b *boxControlBackend) ReplaceBox(_ context.Context, projectID int64, _ string) error {
	b.calls = append(b.calls, boxControlCall{verb: "replace", projectID: projectID})
	return nil
}

func (b *boxControlBackend) StopBox(_ context.Context, projectID int64, image string) error {
	b.calls = append(b.calls, boxControlCall{verb: "stop", projectID: projectID, image: image})
	return nil
}

func (b *boxControlBackend) RemoveBox(_ context.Context, projectID int64, _ string, withHome bool) error {
	b.calls = append(b.calls, boxControlCall{verb: "remove", projectID: projectID, withHome: withHome})
	return nil
}
