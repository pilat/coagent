package managerdiscovery

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/projectpath"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
)

func newTemporaryTestService(t *testing.T) (*Service, string) {
	t.Helper()
	store, _ := newProjectTestManager(t)
	root := t.TempDir()
	return New(store, &config.Config{UnifiedConfig: &config.UnifiedConfig{ProjectsRoot: root}}, nil), root
}

func TestCreateProject_TemporaryLivesUnderTheTemporaryRoot(t *testing.T) {
	svc, root := newTemporaryTestService(t)
	created, err := svc.CreateProject(t.Context(), controllerapi.ProjectCreateData{Name: "scratch", Temporary: true})
	require.NoError(t, err)
	want := filepath.Join(root, projectpath.TemporaryDirName, "scratch")
	assert.Equal(t, want, created.Path)
	assert.Equal(t, "scratch", created.Name)
	assert.DirExists(t, want)

	again, err := svc.CreateProject(t.Context(), controllerapi.ProjectCreateData{Name: "scratch", Temporary: true})
	require.NoError(t, err)
	assert.Equal(t, created.ID, again.ID, "a named temporary project reopens like any project")

	assert.True(t, svc.IsTemporary(want))
	assert.True(t, svc.IsTemporary(want+string(filepath.Separator)))
	assert.False(t, svc.IsTemporary(filepath.Join(root, "scratch")), "an ordinary project is not temporary")
	assert.False(t, svc.IsTemporary(filepath.Join(want, "nested")), "only direct children are temporary")
	assert.False(t, svc.IsTemporary(filepath.Join(root, projectpath.TemporaryDirName)))
	assert.False(t, (*Service)(nil).IsTemporary(want))
}

func TestCreateProject_GeneratedTemporaryNamesNeverReopenADirectory(t *testing.T) {
	svc, root := newTemporaryTestService(t)
	pattern := regexp.MustCompile(`^tmp-\d{4}-\d{4}-[0-9a-f]{4}$`)
	seen := map[string]bool{}
	ids := map[int64]bool{}
	for range 20 {
		created, err := svc.CreateProject(t.Context(), controllerapi.ProjectCreateData{Temporary: true})
		require.NoError(t, err)
		assert.Regexp(t, pattern, created.Name)
		assert.Equal(t, filepath.Join(root, projectpath.TemporaryDirName, created.Name), created.Path)
		entries, err := os.ReadDir(created.Path)
		require.NoError(t, err)
		assert.Empty(t, entries, "a generated name gets a fresh directory, never an earlier project's")
		require.NoError(t, os.WriteFile(filepath.Join(created.Path, "marker"), nil, 0o600))
		assert.False(t, seen[created.Path])
		assert.False(t, ids[created.ID])
		seen[created.Path], ids[created.ID] = true, true
	}
}

func TestCreateProject_TemporaryNamesAreSanitized(t *testing.T) {
	svc, root := newTemporaryTestService(t)
	for _, name := range []string{"../escape", "a/b", `a\b`, "a:b", ".hidden", ".", "..", "   "} {
		_, err := svc.CreateProject(t.Context(), controllerapi.ProjectCreateData{Name: name, Temporary: true})
		require.Error(t, err, "%q", name)
	}
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	for _, entry := range entries {
		assert.Equal(t, projectpath.TemporaryDirName, entry.Name(), "a refused name creates nothing outside")
	}
	if inner, err := os.ReadDir(filepath.Join(root, projectpath.TemporaryDirName)); err == nil {
		assert.Empty(t, inner, "a refused name creates nothing inside")
	}
}

// A temporary project is listed, flagged, only while it has a live root; ordinary projects as before.
func TestListRecentProjects_ShowsTemporaryProjectsOnlyWithALiveRoot(t *testing.T) {
	store, db := newProjectTestManager(t)
	root := t.TempDir()
	svc := New(store, &config.Config{UnifiedConfig: &config.UnifiedConfig{ProjectsRoot: root}}, nil)
	ctx := t.Context()
	ordinary, err := svc.CreateProject(ctx, controllerapi.ProjectCreateData{Name: "posts"})
	require.NoError(t, err)
	scratch, err := svc.CreateProject(ctx, controllerapi.ProjectCreateData{Temporary: true})
	require.NoError(t, err)

	listed := func() map[int64]bool {
		t.Helper()
		result, err := svc.ListRecentProjects(ctx)
		require.NoError(t, err)
		flags := map[int64]bool{}
		for _, project := range result.Projects {
			flags[project.ID] = project.Temporary
		}
		return flags
	}
	assert.Equal(t, map[int64]bool{ordinary.ID: false}, listed(), "no live root hides a temporary project")

	rootID := sessionstoretest.BareRoot(t, db, scratch.ID, "m", "", nil)
	assert.Equal(t, map[int64]bool{ordinary.ID: false, scratch.ID: true}, listed())

	_, err = db.ExecContext(ctx, `UPDATE sessions SET killed_at = CURRENT_TIMESTAMP, status = 'killed' WHERE id = ?`,
		rootID)
	require.NoError(t, err)
	assert.Equal(t, map[int64]bool{ordinary.ID: false}, listed(), "a killed root is not live")
}
