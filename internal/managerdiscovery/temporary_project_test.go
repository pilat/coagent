package managerdiscovery

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/projectpath"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
)

// A temporary project is listed, flagged, only while it has a live root; ordinary projects as before.
func TestListRecentProjects_ShowsTemporaryProjectsOnlyWithALiveRoot(t *testing.T) {
	store, db := newProjectTestManager(t)
	root := t.TempDir()
	svc := New(
		store,
		environment.New(nil, nil),
		&config.Config{UnifiedConfig: &config.UnifiedConfig{ProjectsRoot: root}},
	)
	ctx := t.Context()
	ordinary, err := createProjectFixture(t, svc, controllerapi.ProjectCreateData{Name: "posts"})
	require.NoError(t, err)
	scratch, err := createProjectFixture(t, svc, controllerapi.ProjectCreateData{Temporary: true})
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
	sessionstoretest.BareRoot(t, db, ordinary.ID, "m", "", map[string]any{
		"repo_root": scratch.Path, "coagent_worktree_origin": "controller-created-v1",
	})
	assert.Equal(
		t,
		map[int64]bool{ordinary.ID: false},
		listed(),
		"another project's root does not keep a temporary project listed",
	)

	rootID := sessionstoretest.BareRoot(t, db, scratch.ID, "m", "", nil)
	assert.Equal(t, map[int64]bool{ordinary.ID: false, scratch.ID: true}, listed())

	_, err = db.ExecContext(ctx, `UPDATE sessions SET killed_at = CURRENT_TIMESTAMP, status = 'killed' WHERE id = ?`,
		rootID)
	require.NoError(t, err)
	assert.Equal(t, map[int64]bool{ordinary.ID: false}, listed(), "a killed root is not live")
}

func createProjectFixture(
	t *testing.T,
	svc *Service,
	data controllerapi.ProjectCreateData,
) (*controllerapi.ProjectCreateResultData, error) {
	t.Helper()
	root := projectpath.ResolveRoot(svc.unifiedConfig())
	name := data.Name
	if data.Temporary {
		root = projectpath.ResolveTemporaryRoot(svc.unifiedConfig())
		if name == "" {
			name = "scratch"
		}
	}
	path := filepath.Join(root, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, err
	}
	id, err := svc.backend.GetOrCreateProject(t.Context(), path)
	return &controllerapi.ProjectCreateResultData{ID: id, Name: name, Path: path}, err
}
