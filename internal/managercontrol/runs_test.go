package managercontrol

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipelinestore"
)

func TestAppRuns_StayInScope(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	inside, outside := f.pipeline(t, f.p), f.pipeline(t, f.q)
	owner := f.factory.ForManager("owner")
	start := func(control controllerapi.Controller, id int64, key string) (int64, error) {
		return control.StartRun(t.Context(), controllerapi.RunStart{PipelineID: id, IdempotencyKey: key})
	}
	hidden, err := start(owner, outside.ID, "1")
	require.NoError(t, err)
	repeated, err := start(owner, inside.ID, "1")
	require.NoError(t, err)
	assert.Equal(t, hidden, repeated, "one client's key names one start, whatever the pipeline")
	theirs, err := start(owner, inside.ID, "2")
	require.NoError(t, err)

	app := f.control(t, []string{f.p})
	_, unknown := start(app, 999, "1")
	_, err = start(app, outside.ID, "1")
	assertAppRunDenied(t, unknown, "pipeline")
	assertAppRunDenied(t, err, "pipeline")
	require.ErrorIs(t, err, controllerapi.ErrNoPipeline)
	require.EqualError(t, err, unknown.Error(), "an app cannot tell another project's pipeline from none")
	own, err := start(app, inside.ID, "1")
	require.NoError(t, err)
	assert.NotEqual(t, hidden, own, "keys of different clients never collide")

	runs, _, err := app.ListRuns(t.Context(), controllerapi.RunQuery{Limit: 10})
	require.NoError(t, err)
	require.Len(t, runs, 2)
	assert.Equal(t, []string{"app:bot", "operator"}, []string{runs[0].StartedBy, runs[1].StartedBy})
	_, _, err = app.ListRuns(t.Context(), controllerapi.RunQuery{WorkDirs: []string{f.q}, Limit: 10})
	assertAppRunDenied(t, err, "no project at")
	_, err = app.Run(t.Context(), hidden)
	assertAppRunDenied(t, err, "not found")

	assertAppRunDenied(t, app.StopRun(t.Context(), hidden), "not found")
	assertAppRunDenied(t, app.StopRun(t.Context(), theirs), "was not started by this app")
	require.NoError(t, app.StopRun(t.Context(), own))
	require.NoError(t, owner.StopRun(t.Context(), theirs))
	assert.Equal(t, []appBackendCall{
		{verb: "stop run", app: "bot", id: own}, {verb: "stop run", id: theirs},
	}, f.backend.calls)
	assertAppRunDenied(t, app.RunAgain(t.Context(), own, "A"), "an app cannot run a block again")
}

func (b *appTestBackend) StartRun(ctx context.Context, start controllerapi.RunStart, startedBy string) (int64, error) {
	progress, err := b.pipelines.StartRun(ctx, pipelinestore.Launch{
		PipelineID: start.PipelineID, StartedBy: startedBy, Key: start.IdempotencyKey,
	})
	return progress.RunID, err
}

func (b *appTestBackend) StopRun(_ context.Context, id int64, app string) error {
	b.calls = append(b.calls, appBackendCall{verb: "stop run", app: app, id: id})
	return nil
}

func assertAppRunDenied(t *testing.T, err error, message string) {
	t.Helper()
	require.ErrorContains(t, err, message)
	var denied controllerapi.OperatorRefusalError
	require.ErrorAs(t, err, &denied)
}
