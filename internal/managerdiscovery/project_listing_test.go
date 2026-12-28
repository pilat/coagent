package managerdiscovery

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/projectpath"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
)

const oldWorktreesDirName = "worktrees"

func TestListRecentProjects_ListsRegisteredProjectsWhoseDirectoryExists(t *testing.T) {
	cases := []struct {
		name, location        string
		missing, file, hidden bool
		live, listed, under   bool
	}{
		{name: "directly under the projects root", location: "direct", listed: true, under: true},
		{name: "elsewhere all sessions killed", location: "outside", listed: true},
		{name: "elsewhere a live session", location: "outside", live: true, listed: true},
		{name: "below another project", location: "nested", listed: true},
		{name: "missing under the projects root", location: "direct", missing: true},
		{name: "missing elsewhere with a live session", location: "outside", missing: true, live: true},
		{name: "a file", location: "direct", file: true},
		{name: "an old worktree with a live session", location: "worktree", live: true, listed: true},
		{name: "an old worktree with no live session", location: "worktree", listed: true},
		{name: "temporary all sessions killed", location: "temporary"},
		{name: "temporary a live session", location: "temporary", live: true, listed: true},
		{name: "hidden with a live session", location: "direct", hidden: true, live: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, db := newProjectTestManager(t)
			home, root := t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			paths := map[string]string{
				"direct":    filepath.Join(root, "posts"),
				"outside":   filepath.Join(t.TempDir(), "posts"),
				"nested":    filepath.Join(root, "posts", "sub"),
				"temporary": filepath.Join(root, projectpath.TemporaryDirName, "scratch"),
				"worktree": filepath.Join(
					home,
					coagenthome.DirName,
					oldWorktreesDirName,
					"repo-01234567",
					"fix",
				),
			}
			dir := paths[tc.location]
			if tc.location == "nested" {
				_, err := store.GetOrCreateProject(t.Context(), filepath.Dir(dir))
				require.NoError(t, err)
			}
			if tc.file {
				require.NoError(t, os.WriteFile(dir, nil, 0o600))
			} else if !tc.missing {
				require.NoError(t, os.MkdirAll(dir, 0o755))
			}
			id, err := store.GetOrCreateProject(t.Context(), dir)
			require.NoError(t, err)
			session := sessionstoretest.BareRoot(t, db, id, "m", "", nil)
			if !tc.live {
				_, err = db.ExecContext(t.Context(),
					`UPDATE sessions SET killed_at = CURRENT_TIMESTAMP, status = 'killed' WHERE id = ?`, session)
				require.NoError(t, err)
			}
			if tc.hidden {
				_, err = db.ExecContext(t.Context(), `UPDATE projects SET hidden = 1 WHERE id = ?`, id)
				require.NoError(t, err)
			}
			svc := New(store, environment.New(nil, nil), &config.Config{UnifiedConfig: &config.UnifiedConfig{
				ProjectsRoot: root,
			}})
			result, err := svc.ListRecentProjects(t.Context())
			require.NoError(t, err)
			for _, project := range result.Projects {
				if project.ID == id {
					require.True(t, tc.listed, "filtered project was listed")
					assert.Equal(t, dir, project.Path)
					assert.Equal(t, tc.under, project.UnderProjectsRoot)
					assert.Equal(t, tc.location == "temporary", project.Temporary)
					assert.NotNil(t, project.LastActivity)
					return
				}
			}
			assert.False(t, tc.listed, "registered project was not listed")
		})
	}
}
