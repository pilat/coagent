package managercontrol

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestStartRun_RepeatedKeySurvivesPipelineRemovalAndMissingFolder(t *testing.T) {
	for _, actor := range []string{"operator", "app"} {
		for _, changed := range []string{"removed", "missing folder", "removed and missing folder"} {
			t.Run(actor+"/"+changed, func(t *testing.T) {
				t.Parallel()
				f := newAppFixture(t)
				original := f.pipeline(t, f.p)
				other := f.pipeline(t, f.q)
				control := retryControl(f, actor, "starter", []string{f.p})
				initial, err := retryStart(t, control, original.ID)
				require.NoError(t, err)
				changeRunProject(t, f, original.ID, changed)
				repeated, err := retryStart(t, control, original.ID)
				require.NoError(t, err)
				assert.Equal(t, initial, repeated)
				repeated, err = retryStart(t, control, other.ID)
				require.NoError(t, err)
				assert.Equal(t, initial, repeated, "a client key keeps its original start")
				independent, err := retryStart(t, retryControl(f, actor, "another", []string{f.q}), other.ID)
				require.NoError(t, err)
				assert.NotEqual(t, initial, independent, "another client's key starts its own run")
				var count int
				require.NoError(t, f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM runs`).Scan(&count))
				assert.Equal(t, 2, count)
			})
		}
	}
}

func TestStartRun_RepeatedKeyKeepsTheOriginalProjectsScope(t *testing.T) {
	for _, changed := range []string{"removed", "missing folder", "removed and missing folder"} {
		t.Run(changed, func(t *testing.T) {
			t.Parallel()
			f := newAppFixture(t)
			original := f.pipeline(t, f.p)
			other := f.pipeline(t, f.q)
			_, err := retryStart(t, f.factory.ForApp("starter", []string{f.p}), original.ID)
			require.NoError(t, err)
			changeRunProject(t, f, original.ID, changed)
			scoped := f.factory.ForApp("starter", []string{f.q})
			_, unknown := scoped.StartRun(
				t.Context(),
				controllerapi.RunStart{PipelineID: 999, IdempotencyKey: "unknown"},
			)
			require.ErrorIs(t, unknown, controllerapi.ErrNoPipeline)
			_, err = retryStart(t, scoped, other.ID)
			require.ErrorIs(t, err, controllerapi.ErrNoPipeline)
			require.EqualError(t, err, unknown.Error(), "a retry cannot reveal a run outside the app's current scope")
			var count int
			require.NoError(t, f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM runs`).Scan(&count))
			assert.Equal(t, 1, count)
		})
	}
}

func TestStartRun_EmptyKeyHasNoPreviousRun(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	control, ok := f.factory.ForManager("starter").(*controller)
	require.True(t, ok)
	_, err := retryStart(t, control, f.pipeline(t, f.p).ID)
	require.NoError(t, err)

	previous, err := control.previousRun(t.Context(), "", nil)
	require.NoError(t, err)
	assert.Zero(t, previous, "no key must not select the newest run")
}

func retryControl(f *appFixture, actor, client string, projects []string) controllerapi.Controller {
	if actor == "app" {
		return f.factory.ForApp(client, projects)
	}
	return f.factory.ForManager(client)
}

func retryStart(t *testing.T, control controllerapi.Controller, pipeline int64) (int64, error) {
	t.Helper()
	return control.StartRun(t.Context(), controllerapi.RunStart{
		PipelineID: pipeline, IdempotencyKey: "first start",
	})
}

func changeRunProject(t *testing.T, f *appFixture, pipeline int64, changed string) {
	t.Helper()
	if changed != "missing folder" {
		require.NoError(t, f.factory.ForManager("owner").RemovePipeline(t.Context(), pipeline))
	}
	if changed != "removed" {
		require.NoError(t, os.Rename(f.p, filepath.Join(t.TempDir(), "moved-project")))
	}
}
