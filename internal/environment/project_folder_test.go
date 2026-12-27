package environment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdmitFolder(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home", ".coagent")
	project := filepath.Join(base, "project")
	paths := []string{home, project, filepath.Join(home, "private"), filepath.Join(home, "processes"),
		filepath.Join(home, "projects", "one"), filepath.Join(home, "projects", ".temporary", "one"),
		filepath.Join(home, "worktrees", "one")}
	for _, path := range paths {
		require.NoError(t, os.MkdirAll(path, 0o700))
	}
	file := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	link := filepath.Join(base, "link")
	require.NoError(t, os.Symlink(filepath.Dir(home), link))
	last := filepath.Join(base, "last")
	require.NoError(t, os.Symlink(project, last))
	for _, test := range []struct{ name, path, cause string }{
		{name: "missing", path: filepath.Join(base, "absent"), cause: "does not exist"},
		{name: "file", path: file, cause: "not a directory"},
		{name: "last link", path: last, cause: project},
		{name: "middle link", path: filepath.Join(link, ".coagent"), cause: home},
		{name: "home", path: filepath.Dir(home), cause: "would show its box coagent's own folder"},
		{name: "above home", path: base, cause: "would show its box coagent's own folder"},
		{name: "coagent home", path: home, cause: "would show its box coagent's own folder"},
		{name: "private", path: filepath.Join(home, "private"), cause: "would show its box coagent's own folder"},
		{name: "processes", path: filepath.Join(home, "processes"), cause: "would show its box coagent's own folder"},
		{name: "projects root", path: filepath.Join(home, "projects"), cause: "would show its box coagent's own folder"},
		{name: "project", path: filepath.Join(home, "projects", "one")},
		{name: "temporary project", path: filepath.Join(home, "projects", ".temporary", "one")},
		{name: "temporary root", path: filepath.Join(home, "projects", ".temporary")},
		{name: "worktree", path: filepath.Join(home, "worktrees", "one")},
		{name: "outside project", path: project},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := admitFolder(test.path, home)
			if test.cause == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, test.cause)
		})
	}
}
