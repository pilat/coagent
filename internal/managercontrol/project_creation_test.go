package managercontrol

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/managerdiscovery"
	"github.com/pilat/coagent/internal/projectpath"
)

func TestCreateProject_RefusalsStayExact(t *testing.T) {
	t.Parallel()
	for _, temporary := range []bool{false, true} {
		t.Run(fmt.Sprint(temporary), func(t *testing.T) {
			f := newAppFixture(t)
			root := filepath.Dir(f.p)
			if temporary {
				root = filepath.Join(root, ".temporary")
				require.NoError(t, os.MkdirAll(root, 0o755))
			}

			file := filepath.Join(root, "file")
			require.NoError(t, os.WriteFile(file, []byte("not a directory"), 0o600))
			before, err := f.store.ListProjects(t.Context())
			require.NoError(t, err)
			tests := []struct{ name, refusal string }{
				{
					name:    "../escape",
					refusal: `create project: sanitize project name: project name must not contain "/", "\", ":", or a NUL byte`,
				},
				{
					name:    ".hidden",
					refusal: `create project: sanitize project name: project name must not start with "."`,
				},
				{
					name:    "file",
					refusal: fmt.Sprintf("create project: create project dir: mkdir %s: not a directory", file),
				},
			}
			if !temporary {
				tests = append(
					tests,
					struct{ name, refusal string }{
						refusal: "create project: sanitize project name: project name is empty",
					},
				)
			}

			for _, test := range tests {
				result, err := f.factory.ForManager("owner").CreateProject(t.Context(), controllerapi.ProjectCreateData{
					Name:      test.name,
					Temporary: temporary,
				})
				require.EqualError(t, err, test.refusal)
				assert.Nil(t, result)
				after, err := f.store.ListProjects(t.Context())
				require.NoError(t, err)
				assert.Equal(t, before, after)
			}
		})
	}
}

func TestCreateProject_MkdirGetOrCreateIdempotent(t *testing.T) {
	ctx := context.Background()
	f := newAppFixture(t)
	root := filepath.Dir(f.p)
	ctrl := f.factory.ForManager("owner")

	res, err := ctrl.CreateProject(ctx, controllerapi.ProjectCreateData{Name: "посты"})
	require.NoError(t, err)
	assert.Positive(t, res.ID)
	assert.Equal(t, "посты", res.Name)
	assert.Equal(t, filepath.Join(root, "посты"), res.Path)

	info, statErr := os.Stat(res.Path)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())

	// Repeat with the same name: same id, no error (get-or-create is idempotent).
	res2, err := ctrl.CreateProject(ctx, controllerapi.ProjectCreateData{Name: "посты"})
	require.NoError(t, err)
	assert.Equal(t, res.ID, res2.ID)
}

func TestCreateProject_RejectsBadName(t *testing.T) {
	f := newAppFixture(t)
	ctrl := f.factory.ForManager("owner")

	_, err := ctrl.CreateProject(context.Background(), controllerapi.ProjectCreateData{Name: "../escape"})
	require.Error(t, err)
}

func TestCreateProject_TemporaryLivesUnderTheTemporaryRoot(t *testing.T) {
	svc, root, discovery := newTemporaryTestService(t)
	created, err := svc.CreateProject(t.Context(), controllerapi.ProjectCreateData{Name: "scratch", Temporary: true})
	require.NoError(t, err)
	want := filepath.Join(root, projectpath.TemporaryDirName, "scratch")
	assert.Equal(t, want, created.Path)
	assert.Equal(t, "scratch", created.Name)
	assert.DirExists(t, want)

	again, err := svc.CreateProject(t.Context(), controllerapi.ProjectCreateData{Name: "scratch", Temporary: true})
	require.NoError(t, err)
	assert.Equal(t, created.ID, again.ID, "a named temporary project reopens like any project")

	assert.True(t, discovery.IsTemporary(want))
	assert.True(t, discovery.IsTemporary(want+string(filepath.Separator)))
	assert.False(t, discovery.IsTemporary(filepath.Join(root, "scratch")), "an ordinary project is not temporary")
	assert.False(t, discovery.IsTemporary(filepath.Join(want, "nested")), "only direct children are temporary")
	assert.False(t, discovery.IsTemporary(filepath.Join(root, projectpath.TemporaryDirName)))
	assert.False(t, (*managerdiscovery.Service)(nil).IsTemporary(want))
}

func TestCreateProject_GeneratedTemporaryNamesNeverReopenADirectory(t *testing.T) {
	svc, root, _ := newTemporaryTestService(t)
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
	svc, root, _ := newTemporaryTestService(t)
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

func newTemporaryTestService(t *testing.T) (controllerapi.Controller, string, *managerdiscovery.Service) {
	t.Helper()
	_, store, _, _ := newChatControl(t)
	root := t.TempDir()
	cfg := &config.Config{UnifiedConfig: &config.UnifiedConfig{ProjectsRoot: root}}
	environments := environment.New(cfg.UnifiedConfig, nil)
	discovery := managerdiscovery.New(store, environments, cfg)
	return New(nil, store, nil, nil, environments, discovery, nil, nil, nil).ForManager("owner"), root, discovery
}
