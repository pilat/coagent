package environment

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReplaceBox_LeavesAForeignContainerThatAppearsAfterTheCheck(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, f.service.CreateBox(t.Context(), 7, f.folder))
	release := holdBoxCall(t, f, "hold-image")
	defer release()
	finished := make(chan error, 1)
	go func() { finished <- f.service.ReplaceBox(t.Context(), 7, f.folder) }()
	f.waitCall(t, "image", "")
	f.docker(t, "rm", "--force", f.box.name)
	foreign := f.docker(t, "create", "--name", f.box.name,
		"--label", boxShapeLabel+"=foreign", "fixture/image", "infinity")
	assert.NotEqual(t, f.box.name, foreign)
	path := filepath.Join(f.state, f.box.name, "args.json")
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	stops := f.count(t, "stop")
	removals := f.count(t, "rm")
	release()
	select {
	case err := <-finished:
		require.ErrorContains(t, err, "container name is already in use")
	case <-time.After(10 * time.Second):
		t.Fatal("replacement did not finish")
	}
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, before, after)
	assert.Equal(t, stops, f.count(t, "stop"))
	assert.Equal(t, removals, f.count(t, "rm"))
}

func TestBox_LeavingAReplacedContainerLeavesTheForeignOneUntouched(t *testing.T) {
	f := newBoxFixture(t)
	f.enter(t)
	f.docker(t, "rm", "--force", f.box.name)
	foreign := f.docker(t, "create", "--name", f.box.name,
		"--label", boxShapeLabel+"=foreign", "fixture/image", "infinity")
	f.docker(t, "start", foreign)
	stops := f.count(t, "stop")
	require.NoError(t, f.box.leave(t.Context(), "", false))
	for _, call := range f.calls(t, "stop")[stops:] {
		assert.NotContains(t, call, foreign)
		assert.NotContains(t, call, f.box.name)
	}

	assert.Equal(t, "true", f.docker(t, "inspect", "--format", "{{.State.Running}}", foreign))
	assert.Zero(t, f.box.inside)
}

func TestBox_LeavesWhenItsIDWasReplacedWithinTheSameHome(t *testing.T) {
	f := newBoxFixture(t)
	f.enter(t)
	original := f.box.containerID
	f.docker(t, "rm", "--force", original)
	replacement := f.docker(t, "create", "--name", f.box.name,
		"--label", boxHomeLabel+"="+f.box.home,
		"--label", boxShapeLabel+"=replacement", "fixture/image", "infinity")
	f.docker(t, "start", replacement)
	stops := f.count(t, "stop")
	unchanged, err := f.box.unchanged(t.Context())
	require.NoError(t, err)
	assert.False(t, unchanged)
	err = f.box.leave(t.Context(), "", false)
	require.NoError(t, err)
	assert.Zero(t, f.box.inside)
	for _, call := range f.calls(t, "stop")[stops:] {
		assert.NotContains(t, call, replacement)
		assert.NotContains(t, call, f.box.name)
	}

	assert.Equal(t, "true", f.docker(t, "inspect", "--format", "{{.State.Running}}", replacement))
}
