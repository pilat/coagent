package environment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestCreateBox_LeavesAStoppedBoxAndRefusesASecondOne(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))

	boxes, err := f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []BoxState{{ProjectID: 7, Image: config.BoxConfig{}.ImageName()}}, boxes)
	require.ErrorContains(t, f.service.CreateBox(t.Context(), 7, f.folder), "has a box already")

	f.enter(t)
	assert.Equal(t, 1, f.count(t, "create"), "the first agent uses the box that was made")
}

func TestCreateBox_RefusesAFolderThatIsGoneBeforeDockerIsAsked(t *testing.T) {
	f := newBoxFixture(t)
	before := f.count(t, "ps")
	require.NoError(t, os.Remove(f.folder))
	require.ErrorContains(t, f.service.CreateBox(t.Context(), 7, f.folder), "does not exist")
	assert.Zero(t, f.count(t, "create"))
	assert.Equal(t, before, f.count(t, "ps"))
}

func TestRemoveBox_KeepsTheHomeUnlessItIsAskedFor(t *testing.T) {
	f := newBoxFixture(t)

	f.enter(t)
	require.ErrorIs(t, f.service.RemoveBox(t.Context(), 7, f.folder, true), ErrBoxInUse)
	assert.Zero(t, f.count(t, "rm"))
	require.NoError(t, f.box.leave(t.Context(), "", false))

	other := f.box.home + "-other"
	seedBoxForCleanup(t, f, boxName(other, 7), f.folder, other)

	require.NoError(t, f.service.RemoveBox(t.Context(), 7, f.folder, false))
	volumes, err := f.box.docker.folderLabels(t.Context(), boxHomeFilter(f.box.home))
	require.NoError(t, err)
	assert.Equal(t, map[string]string{f.box.name: f.folder}, volumes, "the home files stay")

	f.enter(t)
	require.NoError(t, f.box.leave(t.Context(), "", false))
	require.NoError(t, os.RemoveAll(f.folder))
	require.NoError(t, f.service.RemoveBox(t.Context(), 7, f.folder, true), "the folder may be gone")
	removals := f.calls(t, "rm")
	require.Len(t, removals, 2)
	for _, call := range removals {
		require.Len(t, call, 3)
		assert.Equal(t, []string{"rm", "--force"}, call[:2])
		assert.NotEqual(t, f.box.name, call[2])
		assert.True(t, strings.HasPrefix(call[2], "fixture-"+f.box.name+"-"))
	}

	volumes, err = f.box.docker.folderLabels(t.Context())
	require.NoError(t, err)
	assert.Equal(t, map[string]string{boxName(other, 7): f.folder}, volumes, "another home's box is untouched")
	require.NoError(t, f.service.RemoveBox(t.Context(), 7, f.folder, true), "nothing left to remove")
}

func TestReplaceBox_LoadsTheImageBeforeTheOldBoxGoes(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
	original := f.box.containerID
	require.NoError(t, os.WriteFile(filepath.Join(f.state, "missing-image"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(f.state, "fail-pull"), []byte("manifest unknown"), 0o600))

	require.ErrorContains(t, f.service.ReplaceBox(t.Context(), 7, f.folder), "manifest unknown")
	assert.Zero(t, f.count(t, "rm"), "the old box is still there")

	require.NoError(t, os.Remove(filepath.Join(f.state, "fail-pull")))
	require.NoError(t, f.service.ReplaceBox(t.Context(), 7, f.folder))
	assert.Equal(t, [][]string{{"rm", "--force", original}}, f.calls(t, "rm"))
	created := f.calls(t, "create")
	require.Len(t, created, 2)
	assert.Contains(t, created[1], config.BoxConfig{}.ImageName(), "the image in use, whatever config.yaml says by now")

	volumes, err := f.box.docker.folderLabels(t.Context(), boxHomeFilter(f.box.home))
	require.NoError(t, err)
	assert.Equal(t, map[string]string{f.box.name: f.folder}, volumes, "the home files stay")

	f.enter(t)
	require.ErrorIs(t, f.service.ReplaceBox(t.Context(), 7, f.folder), ErrBoxInUse)
}

func TestReplaceBox_SaysThatTheOldBoxIsGoneWhenTheNewOneCannotBeMade(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
	require.NoError(t, os.WriteFile(filepath.Join(f.state, "fail-prepare"), []byte("no shell"), 0o600))
	require.ErrorContains(t, f.service.ReplaceBox(t.Context(), 7, f.folder), "the old box is removed, but")

	boxes, err := f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Empty(t, boxes, "a container that cannot serve is no box")
	require.NoError(t, os.Remove(filepath.Join(f.state, "fail-prepare")))
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder), "the row's next act works")
}
