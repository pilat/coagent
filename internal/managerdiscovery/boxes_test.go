package managerdiscovery

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
)

type listedBoxes struct {
	environment.Service
	boxes []environment.BoxState
	err   error
}

func (l listedBoxes) ListBoxes(context.Context) ([]environment.BoxState, error) {
	return l.boxes, l.err
}

func TestListBoxes_NamesTheProjectOfEveryBox(t *testing.T) {
	store, db := newProjectTestManager(t)
	root := t.TempDir()
	listed := listedBoxes{Service: environment.New(nil, nil)}
	want := &controllerapi.BoxListData{DefaultBoxImage: "new/image:2"}
	for _, name := range []string{"ordinary", "hidden", "missing", "temporary"} {
		dir := filepath.Join(root, name)
		if name == "ordinary" {
			dir = t.TempDir()
		}
		if name == "temporary" {
			dir = filepath.Join(root, ".temporary", name)
		}
		id, err := store.GetOrCreateProject(t.Context(), dir)
		require.NoError(t, err)
		if name == "hidden" {
			_, err = db.ExecContext(t.Context(), `UPDATE projects SET hidden = 1 WHERE id = ?`, id)
			require.NoError(t, err)
		}
		listed.boxes = append(listed.boxes, environment.BoxState{
			ProjectID: id, Image: "old/image:1", Running: name == "ordinary", ContainerID: strings.Repeat("a", 64),
		})
		want.Boxes = append(want.Boxes, controllerapi.BoxInfo{
			WorkDir: dir, ProjectName: filepath.Base(dir), Image: "old/image:1", Running: name == "ordinary",
			ContainerID: strings.Repeat("a", 64),
		})
	}
	_, err := store.GetOrCreateProject(t.Context(), filepath.Join(root, "without-box"))
	require.NoError(t, err)
	listed.boxes = append(listed.boxes, environment.BoxState{ProjectID: 1000, Image: "gone"})
	cfg := &config.Config{UnifiedConfig: &config.UnifiedConfig{
		ProjectsRoot: root, Box: config.BoxConfig{Image: "new/image:2"},
	}}
	result, err := New(store, listed, cfg).ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Equal(t, want, result)
}

func TestListBoxes_DockerDownLeavesProjectsListed(t *testing.T) {
	store, _ := newProjectTestManager(t)
	dir := t.TempDir()
	_, err := store.GetOrCreateProject(t.Context(), dir)
	require.NoError(t, err)
	svc := New(store, listedBoxes{Service: environment.New(nil, nil), err: errors.New("no daemon")}, &config.Config{})
	_, err = svc.ListBoxes(t.Context())
	require.ErrorIs(t, err, controllerapi.ErrDockerUnavailable)
	require.ErrorContains(t, err, "no daemon")
	projects, err := svc.ListRecentProjects(t.Context())
	require.NoError(t, err)
	assert.NotEmpty(t, projects.Projects)
}

func TestListSecrets_NamesAndHostsWithoutAnyValue(t *testing.T) {
	value := strings.Repeat("walk-example-", 4)
	unified, err := config.ParseAndResolve([]byte(
		"box:\n  secrets:\n    SECOND: [api.example.com, example.com]\n    FIRST: [example.org]\n",
	), config.Secrets{"FIRST": value + "1", "SECOND": value + "2"})
	require.NoError(t, err)
	svc := New(nil, nil, &config.Config{UnifiedConfig: unified, SecretValues: []string{value + "1", value + "2"}})
	secrets, err := svc.ListSecrets(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []controllerapi.SecretInfo{
		{Name: "FIRST", Hosts: []string{"example.org"}},
		{Name: "SECOND", Hosts: []string{"api.example.com", "example.com"}},
	}, secrets)
	encoded, err := json.Marshal(secrets)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), value)
	svc.cfg.SecretValues = nil
	withoutValues, err := svc.ListSecrets(t.Context())
	require.NoError(t, err)
	assert.Equal(t, secrets, withoutValues)

	secrets, err = New(nil, nil, &config.Config{}).ListSecrets(t.Context())
	require.NoError(t, err)
	assert.Empty(t, secrets)
}
