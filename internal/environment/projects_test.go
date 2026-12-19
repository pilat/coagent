package environment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestCreateProject_StaysUnderItsRoot(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"ordinary", "temporary"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			root := filepath.Join(base, "projects")
			require.NoError(t, os.Mkdir(root, 0o755))
			svc := New(&config.UnifiedConfig{ProjectsRoot: root}, nil)
			create := svc.CreateProject
			if kind == "temporary" {
				create = svc.CreateTemporaryProject
			}

			for _, name := range []string{"../escape", "/abs", "a/b", ".", "..", ".temporary", "a:b", "   ", " ../escape ", "a\x00b", `a\b`} {
				_, err := create(t.Context(), name)
				require.Error(t, err, "%q", name)
				entries, err := os.ReadDir(base)
				require.NoError(t, err)
				require.Len(t, entries, 1)
				assert.Equal(t, "projects", entries[0].Name())
				entries, err = os.ReadDir(root)
				require.NoError(t, err)
				assert.Empty(t, entries)
			}

			created, err := create(t.Context(), " good ")
			require.NoError(t, err)
			if kind == "temporary" {
				root = filepath.Join(root, ".temporary")
			}

			assert.Equal(t, filepath.Join(root, "good"), created.WorkDir)
			assert.Equal(t, "good", created.Name)
			assert.DirExists(t, created.WorkDir)
		})
	}
}
