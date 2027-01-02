package environment

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

const pipelineImage = "node:22-bookworm"

func TestBoxImages_EachImageHasItsOwnBoxOnOneHome(t *testing.T) {
	f := newBoxFixture(t)
	sessions, run := f.startIn(t, ""), f.startIn(t, pipelineImage)

	created := f.calls(t, "create")
	require.Len(t, created, 2)
	home := "--mount=type=volume,src=" + f.box.volume + ",dst=" + f.home
	assert.Contains(t, created[0], boxImageLabel+"=", "an image made from a box brings that box's labels")
	for i, image := range []string{config.BoxConfig{}.ImageName(), pipelineImage} {
		assert.Equal(t, image, created[i][len(created[i])-2])
		assert.Contains(t, created[i], home, "the home files are the project's")
	}

	boundaries := make([][]string, len(created))
	for i, call := range created {
		boundaries[i] = slices.DeleteFunc(slices.Clone(call[4:len(call)-2]), func(arg string) bool {
			return arg == "--label" || strings.HasPrefix(arg, boxImageLabel+"=")
		})
	}
	assert.Equal(t, boundaries[0], boundaries[1], "an image changes nothing else about a box")
	assert.Equal(t, f.box.volume, sessions.box.name, "a box made before images were named stays the default one")

	entered := f.calls(t, "exec")
	assert.Contains(t, entered[len(entered)-1], run.box.containerID)
	assert.NotEqual(t, sessions.box.containerID, run.box.containerID)

	run.Kill()
	boxDone(t, run)
	boxes, err := f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.ElementsMatch(t, []BoxState{
		{ProjectID: 7, ContainerID: sessions.box.containerID, Image: config.BoxConfig{}.ImageName(), Running: true},
		{ProjectID: 7, ContainerID: run.box.containerID, ForImage: pipelineImage, Image: pipelineImage},
	}, boxes, "the last agent stops its own box only")
}

func TestBoxImages_OneImageIsOneBox(t *testing.T) {
	f := newBoxFixture(t)
	first, second := f.startIn(t, pipelineImage), f.startIn(t, pipelineImage)
	assert.Same(t, first.box, second.box)
	assert.Equal(t, 1, f.count(t, "create"))
}

func TestBoxImages_ActsReachOneBox(t *testing.T) {
	f := newBoxFixture(t)
	f.startIn(t, "")
	require.NoError(t, f.service.CreateBox(t.Context(), f.imageRef()))
	require.NoError(t, f.service.ReplaceBox(t.Context(), f.imageRef()), "work in another box is no reason to refuse")
	require.ErrorContains(t, f.service.RemoveBox(t.Context(), f.imageRef(), true), "uses the same home files")

	require.NoError(t, f.service.RemoveBox(t.Context(), f.imageRef(), false))
	boxes, err := f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []BoxState{
		{ProjectID: 7, ContainerID: f.box.containerID, Image: config.BoxConfig{}.ImageName(), Running: true},
	}, boxes)
}

func TestBoxImages_TheLastBoxTakesTheHomeFiles(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), f.ref()))
	require.NoError(t, f.service.CreateBox(t.Context(), f.imageRef()))
	require.ErrorContains(t, f.service.RemoveBox(t.Context(), f.ref(), true), "uses the same home files")
	assert.Zero(t, f.count(t, "rm"), "a refusal removes nothing")

	require.NoError(t, f.service.RemoveBox(t.Context(), f.ref(), false))
	require.NoError(t, f.service.RemoveBox(t.Context(), f.imageRef(), true))
	volumes, err := f.box.docker.folderLabels(t.Context())
	require.NoError(t, err)
	assert.Empty(t, volumes)
}

func TestBoxImages_AMissingFolderTakesEveryBox(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), f.ref()))
	require.NoError(t, f.service.CreateBox(t.Context(), f.imageRef()))
	require.NoError(t, os.RemoveAll(f.folder))
	require.NoError(t, f.service.PrepareBoxes(t.Context()))

	boxes, err := f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Empty(t, boxes)
	volumes, err := f.box.docker.folderLabels(t.Context())
	require.NoError(t, err)
	assert.Empty(t, volumes)
}

func TestBoxImages_AnotherProjectWithTheIDGetsAFreshHome(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), f.imageRef()))
	next := f.folder + "-next"
	require.NoError(t, os.Mkdir(next, 0o700))

	successor, err := New(nil, nil).(*svc).projectBox(BoxRef{ProjectID: 7, WorkDir: next})
	require.NoError(t, err)
	release, err := successor.enter(t.Context())
	require.NoError(t, err)
	release()
	volumes, err := f.box.docker.folderLabels(t.Context())
	require.NoError(t, err)
	assert.Equal(t, map[string]string{f.box.volume: next}, volumes)
}

func TestBoxImages_AnImageDockerCouldMisreadStartsNothing(t *testing.T) {
	f := newBoxFixture(t)
	for _, image := range []string{"--privileged", "a b", "a\nb", strings.Repeat("a", 513)} {
		ref := f.ref()
		ref.Image = image
		require.ErrorContains(t, f.service.CreateBox(t.Context(), ref), "the box's image must not")
	}
	assert.Zero(t, f.count(t, "create"))
}

func (f *boxFixture) imageRef() BoxRef {
	ref := f.ref()
	ref.Image = pipelineImage

	return ref
}

func (f *boxFixture) startIn(t *testing.T, image string) *boxAgent {
	t.Helper()
	tree := f.tree()
	tree.Image = image
	a := f.service.StartAgent(tree, "sh:printf in; exec sleep 20").(*boxAgent)
	t.Cleanup(func() {
		a.Kill()
		boxDone(t, a)
	})
	boxStarted(t, a)

	return a
}
