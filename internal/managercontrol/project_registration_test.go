package managercontrol

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
)

func TestCreateSession_RegistersAnExistingDirectoryOnly(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	operator := f.factory.ForManager("owner")
	before, err := f.store.ListProjects(t.Context())
	require.NoError(t, err)
	missing := filepath.Join(t.TempDir(), "missing")
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, []byte("not a directory"), 0o600))
	for _, test := range []struct{ path, refusal string }{
		{path: missing, refusal: fmt.Sprintf("directory %q does not exist", missing)},
		{path: file, refusal: fmt.Sprintf("%q is not a directory", file)},
	} {
		id, err := operator.CreateSession(t.Context(), controllerapi.SessionCreateData{WorkDir: test.path})
		require.EqualError(t, err, test.refusal)
		assert.Zero(t, id)
		assert.Empty(t, f.backend.calls)
		after, err := f.store.ListProjects(t.Context())
		require.NoError(t, err)
		assert.Equal(t, before, after)
	}
	dir := t.TempDir()
	id, err := operator.CreateSession(t.Context(), controllerapi.SessionCreateData{WorkDir: dir})
	require.NoError(t, err)
	assert.Equal(t, int64(77), id)
	assert.Equal(t, []appBackendCall{{verb: "create"}}, f.backend.calls)
	rows, err := f.store.ListProjects(t.Context())
	require.NoError(t, err)
	require.Len(t, rows, len(before)+1)
	var dirs []string
	for _, row := range rows {
		dirs = append(dirs, row.WorkDir)
	}
	assert.Contains(t, dirs, dir)
}

func TestAppCreateSession_NeverRegistersADirectory(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	dir := t.TempDir()
	before, err := f.store.ListProjects(t.Context())
	require.NoError(t, err)
	for _, scope := range [][]string{{dir}, nil} {
		id, err := f.control(t, scope).CreateSession(t.Context(), controllerapi.SessionCreateData{WorkDir: dir})
		require.EqualError(t, err, fmt.Sprintf("no project at %q", dir))
		assert.Zero(t, id)
	}
	assert.Empty(t, f.backend.calls)
	after, err := f.store.ListProjects(t.Context())
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestAppCreateSession_NeverRevealsAFolderOutsideItsScope(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	for _, dir := range []string{f.p, f.q} {
		_, err := f.store.GetOrCreateProject(t.Context(), dir)
		require.NoError(t, err)
	}

	app := f.control(t, []string{f.p})
	refuse := func(dir string) {
		t.Helper()
		id, err := app.CreateSession(t.Context(), controllerapi.SessionCreateData{WorkDir: dir})
		require.EqualError(t, err, fmt.Sprintf("no project at %q", filepath.Clean(dir)))
		assert.Zero(t, id)
		assert.Empty(t, f.backend.calls)
	}
	refuse(f.q)
	missing := filepath.Join(t.TempDir(), "missing")
	require.NoError(t, os.Rename(f.q, missing))
	refuse(f.q)
	refuse(t.TempDir())
	refuse(filepath.Join(t.TempDir(), "missing"))
	refuse(f.p + "/../q")
}
