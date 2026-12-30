package environment

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoxChanges_LeaveForeignObjectsUntouched(t *testing.T) {
	for _, kind := range []string{"container", "volume"} {
		for _, owner := range []string{"unlabelled", "other home"} {
			t.Run(kind+"/"+owner, func(t *testing.T) {
				f := newBoxFixture(t)
				args := []string{"create", "--name", f.box.name, "--label", boxShapeLabel + "=foreign"}
				path := filepath.Join(f.state, f.box.name, "args.json")
				if kind == "volume" {
					args = []string{"volume", "create"}
					path = filepath.Join(f.state, "volumes", f.box.name)
				}
				if owner == "other home" {
					args = append(args, "--label", boxHomeLabel+"="+f.box.home+"-other")
				}
				if kind == "volume" {
					args = append(args, f.box.name)
				} else {
					args = append(args, "fixture/image", "infinity")
				}
				f.docker(t, args...)
				before, err := os.ReadFile(path)
				require.NoError(t, err)
				require.ErrorContains(t, f.service.CreateBox(t.Context(), 7, f.folder), "not labelled")
				require.ErrorContains(t, f.service.ReplaceBox(t.Context(), 7, f.folder), "not labelled")
				require.Error(t, f.service.RemoveBox(t.Context(), 7, f.folder, true))
				after, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, before, after)
				assert.Zero(t, f.count(t, "start"))
				assert.Zero(t, f.count(t, "stop"))
				assert.Empty(t, boxRemovalCalls(t, f, f.box.name))
			})
		}
	}
}

func TestCreateBox_AFailedStartLeavesNoContainer(t *testing.T) {
	f := newBoxFixture(t)
	f.marker(t, "fail-prepare", "no shell")
	require.ErrorContains(t, f.service.CreateBox(t.Context(), 7, f.folder), "no shell")
	boxes, err := f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Empty(t, boxes)
	assert.FileExists(t, filepath.Join(f.state, "volumes", f.box.name))
	assert.DirExists(t, f.folder)
}

func TestBoxChanges_KeepHomeFilesLabelledForAnotherFolder(t *testing.T) {
	f := newBoxFixture(t)
	f.docker(t, "volume", "create", "--label", boxHomeLabel+"="+f.box.home,
		"--label", boxFolderLabel+"="+f.folder+"-other", f.box.name)
	path := filepath.Join(f.state, "volumes", f.box.name)
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	require.ErrorContains(t, f.service.CreateBox(t.Context(), 7, f.folder), "not labelled")
	require.ErrorContains(t, f.service.ReplaceBox(t.Context(), 7, f.folder), "not labelled")
	require.ErrorContains(t, f.service.RemoveBox(t.Context(), 7, f.folder, true), "not labelled")
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, before, after)
	assert.Empty(t, boxRemovalCalls(t, f, f.box.name))
	assert.Zero(t, f.count(t, "create"))
}

func TestReplaceBox_ACancelledDownloadKeepsTheOldBox(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
	f.marker(t, "missing-image", "")
	release := holdBoxCall(t, f, "hold-pull")
	defer release()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- f.service.ReplaceBox(ctx, 7, f.folder) }()
	f.waitCall(t, "pull", "")
	cancel()
	select {
	case err := <-finished:
		require.Error(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("cancelled download did not end")
	}
	assert.Zero(t, f.count(t, "rm"))
	boxes, err := f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Len(t, boxes, 1)
}

func TestReplaceBox_FinishesAfterRemovalWhenTheCallerLeaves(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
	release := holdBoxCall(t, f, "hold-create")
	defer release()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- f.service.ReplaceBox(ctx, 7, f.folder) }()
	require.Eventually(t, func() bool { return f.count(t, "create") == 2 }, 5*time.Second, 10*time.Millisecond)
	cancel()
	release()
	select {
	case err := <-finished:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("replacement did not finish after its caller left")
	}
	boxes, err := f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	require.Len(t, boxes, 1)
	assert.False(t, boxes[0].Running)
}

func holdBoxCall(t *testing.T, f *boxFixture, name string) func() {
	t.Helper()
	path := f.marker(t, name, "")
	release := sync.OnceFunc(func() { assert.NoError(t, os.Rename(path, path+".released")) })
	t.Cleanup(release)
	return release
}
