package managerdiscovery

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/worktree"
)

// A live root in a coagent-created worktree counts for the project registered at its repository: its activity
// orders that project and it keeps a temporary repository listed. The worktree's own project never shows.
func TestListRecentProjects_CountsWorktreeRootsForTheirRepository(t *testing.T) {
	store, db := newProjectTestManager(t)
	root, worktrees := t.TempDir(), t.TempDir()
	svc := New(store, environment.New(nil, nil), &config.Config{UnifiedConfig: &config.UnifiedConfig{
		ProjectsRoot: root, WorktreesRoot: worktrees,
	}}, nil)
	ctx := t.Context()
	base := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	session := func(project int64, at time.Time, attrs map[string]any) int64 {
		id := sessionstoretest.BareRoot(t, db, project, "m", "", attrs)
		_, err := db.ExecContext(ctx, `UPDATE sessions SET updated_at = ? WHERE id = ?`, at, id)
		require.NoError(t, err)
		return id
	}
	addWorktree := func(name, repo string, at time.Time, attested bool) (int64, int64) {
		dir := worktree.WorktreePath(worktrees, repo, name)
		require.NoError(t, os.MkdirAll(dir, 0o755))
		project, err := store.GetOrCreateNamedProject(ctx, dir, name)
		require.NoError(t, err)
		attrs := map[string]any{"repo_root": repo}
		if attested {
			attrs[controllerapi.SessionAttributeWorktreeOrigin] = controllerapi.WorktreeOriginController
		}
		return project, session(project, at, attrs)
	}
	repo, err := createProjectFixture(t, svc, controllerapi.ProjectCreateData{Name: "coagent"})
	require.NoError(t, err)
	posts, err := createProjectFixture(t, svc, controllerapi.ProjectCreateData{Name: "posts"})
	require.NoError(t, err)
	scratch, err := createProjectFixture(t, svc, controllerapi.ProjectCreateData{Temporary: true})
	require.NoError(t, err)
	session(repo.ID, base.Add(-2*time.Hour), nil)
	session(posts.ID, base.Add(-time.Hour), nil)
	depcheck, _ := addWorktree("coagent-0d5355a4-depcheck", repo.Path, base, true)
	manual, _ := addWorktree("coagent-0d5355a4-manual", repo.Path, base.Add(time.Hour), false)
	scratchTree, scratchRoot := addWorktree("tmp-0d5355a4-try", scratch.Path, base.Add(-3*time.Hour), true)

	listed := func() ([]int64, map[int64]*time.Time) {
		t.Helper()
		result, err := svc.ListRecentProjects(ctx)
		require.NoError(t, err)
		var ids []int64
		activity := map[int64]*time.Time{}
		for _, project := range result.Projects {
			ids = append(ids, project.ID)
			activity[project.ID] = project.LastActivity
		}
		return ids, activity
	}
	ids, activity := listed()
	assert.Equal(t, []int64{repo.ID, posts.ID, scratch.ID}, ids)
	require.NotNil(t, activity[repo.ID])
	assert.True(t, activity[repo.ID].Equal(base), "the attested worktree root counts, the unattested one does not")
	require.NotNil(t, activity[scratch.ID])
	assert.True(t, activity[scratch.ID].Equal(base.Add(-3*time.Hour)))
	for _, id := range []int64{depcheck, manual, scratchTree} {
		assert.NotContains(t, ids, id, "a worktree's own project is not listed")
	}

	_, err = db.ExecContext(ctx, `UPDATE sessions SET killed_at = CURRENT_TIMESTAMP, status = 'killed' WHERE id = ?`,
		scratchRoot)
	require.NoError(t, err)
	ids, _ = listed()
	assert.Equal(t, []int64{repo.ID, posts.ID}, ids, "a killed worktree root no longer keeps a temporary repository")
}
