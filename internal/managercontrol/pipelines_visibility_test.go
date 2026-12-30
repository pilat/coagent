package managercontrol

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestListPipelines_UsesTheProjectDiscoveryListing(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	visible := f.pipeline(t, f.p)
	temporary, err := f.factory.ForManager("owner").CreateProject(t.Context(), controllerapi.ProjectCreateData{
		Name: "idle", Temporary: true,
	})
	require.NoError(t, err)
	gone := filepath.Join(t.TempDir(), "gone")
	require.NoError(t, os.Mkdir(gone, 0o700))

	for _, workDir := range []string{temporary.Path, f.q, gone} {
		saved := f.pipeline(t, workDir)
		_, err := f.db.ExecContext(
			t.Context(),
			`UPDATE projects SET hidden = ? WHERE work_dir = ?`,
			workDir == f.q,
			workDir,
		)
		require.NoError(t, err)
		if workDir == gone {
			require.NoError(t, os.Rename(gone, gone+".moved"))
		}

		listed, err := f.factory.ForManager("owner").ListPipelines(t.Context(), workDir)
		require.NoError(t, err)
		require.Len(t, listed, 1)
		assert.Equal(t, saved.ID, listed[0].ID)
	}

	listed, err := f.factory.ForManager("owner").ListPipelines(t.Context(), "")
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, visible.ID, listed[0].ID)
	assert.DirExists(t, temporary.Path)
}
