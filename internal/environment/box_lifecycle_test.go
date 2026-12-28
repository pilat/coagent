package environment

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBox_AnAgentStartsABoxThatChangedUnderTheOthers(t *testing.T) {
	for _, restarted := range []bool{false, true} {
		t.Run(map[bool]string{false: "ended", true: "restarted"}[restarted], func(t *testing.T) {
			f := newBoxFixture(t)
			f.enter(t)
			oldPID := f.box.pid
			f.docker(t, "stop", "-t", "0", f.box.name)
			if restarted {
				f.docker(t, "start", f.box.name)
			}
			f.enter(t)
			assert.NotEqual(t, oldPID, f.box.pid)
			assert.Equal(t, 2, f.box.inside)
			require.NoError(t, f.box.leave(t.Context(), "unused", true))
			require.NoError(t, f.box.leave(t.Context(), "unused", true))
		})
	}
}

func TestBox_ARemovedContainerCountsAsGone(t *testing.T) {
	f := newBoxFixture(t)
	a := f.start(t, "sleep 300")
	boxStarted(t, a)
	f.docker(t, "rm", "--force", f.box.name)
	boxDone(t, a)
	assert.Equal(t, 0, f.box.inside)
}

func TestBox_StopsWhatAnEarlierServerLeft(t *testing.T) {
	f := newBoxFixture(t)
	f.enter(t)
	next := New(nil, nil).(*svc)
	b, err := next.projectBox(f.tree())
	require.NoError(t, err)
	release, err := b.enter(t.Context())
	require.NoError(t, err)
	release()
	assert.Equal(t, 1, f.count(t, "stop"))
	assert.NotEqual(t, f.box.pid, b.pid)
	require.NoError(t, b.leave(t.Context(), "unused", true))
}

func TestBox_OtherArgumentsMakeAnotherContainer(t *testing.T) {
	previous := time.Local
	time.Local = time.FixedZone("Europe/Berlin", 3600)
	t.Cleanup(func() { time.Local = previous })
	f := newBoxFixture(t)
	f.enter(t)
	require.NoError(t, f.box.leave(t.Context(), "unused", true))
	time.Local = time.FixedZone("Asia/Tokyo", 9*3600)
	f.enter(t)
	assert.Equal(t, 2, f.count(t, "create"))
	assert.Equal(t, 1, f.count(t, "rm"))
	for _, call := range f.calls(t, "volume") {
		assert.NotContains(t, call, "rm")
	}
	require.NoError(t, f.box.leave(t.Context(), "unused", true))
}

func TestBox_RefusesAChangedMount(t *testing.T) {
	f := newBoxFixture(t)
	f.marker(t, "swap-mount", "")
	a := f.start(t, "true")
	boxDone(t, a)
	require.ErrorContains(t, a.Err(), "changed while its box was starting")
	assert.Empty(t, f.calls(t, "exec"))
	assert.Equal(t, 1, f.count(t, "stop"))
}

func TestBox_AFailedPreparationStopsTheContainer(t *testing.T) {
	f := newBoxFixture(t)
	f.marker(t, "fail-prepare", "preparation refused")
	a := f.start(t, "true")
	boxDone(t, a)
	require.ErrorContains(t, a.Err(), "preparation refused")
	assert.Equal(t, 1, f.count(t, "stop"))
}

func TestBox_MountsTheFolderThatWasChecked(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, admitFolder(f.folder, f.box.home))
	other := t.TempDir()
	require.NoError(t, os.Rename(f.folder, f.folder+".old"))
	require.NoError(t, os.Symlink(other, f.folder))
	mounts, err := f.box.findMounts()
	require.NoError(t, err)
	assert.Equal(t, f.folder, mounts[0].source)
	assert.NotEqual(t, other, mounts[0].source)
}

func TestBox_AnUnreachableEngineIsNamed(t *testing.T) {
	f := newBoxFixture(t)
	t.Setenv("PATH", t.TempDir())
	a := f.start(t, "true")
	boxDone(t, a)
	require.ErrorContains(t, a.Err(), "sessions run in Docker, and it cannot be used")
	assert.ErrorContains(t, a.Err(), "docker")
}
