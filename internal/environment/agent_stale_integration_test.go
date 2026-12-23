//go:build integration && linux

package environment

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sandboxpolicy"
)

func TestAgentProcess_StaleAfterAReplacement(t *testing.T) {
	t.Run("read-only carve-out below a denied folder", func(t *testing.T) {
		f := newAgentFixture(t, true)
		dir := fixtureDir(t, filepath.Join(f.base, "private"))
		path := filepath.Join(dir, "known-hosts")
		require.NoError(t, os.WriteFile(path, []byte("first"), 0o600))
		f.request.Tree.Sandbox.Rules = []sandboxpolicy.Rule{{Deny: dir}, {Allow: path}}
		a := f.start(t, "inspect")
		f.report(t, a)
		assert.False(t, a.Stale(), "an untouched read-only carve-out must keep its agent")
		require.NoError(t, os.WriteFile(path+".replacement", []byte("next"), 0o600))
		require.NoError(t, os.Rename(path+".replacement", path))
		assert.True(t, a.Stale(), "a replaced read-only carve-out must retire its stale binding")
	})

	t.Run("changed contents keep the box", func(t *testing.T) {
		f := newAgentFixture(t, true)
		a := f.start(t, "inspect")
		f.report(t, a)
		require.NoError(t, os.WriteFile(filepath.Join(f.request.Tree.WorkDir, "new-content"), []byte("text"), 0o600))
		assert.False(t, a.Stale())
	})
	t.Run("replaced project", func(t *testing.T) {
		f := newAgentFixture(t, true)
		a := f.start(t, "inspect")
		f.report(t, a)
		replaceFixtureDirectory(t, f.request.Tree.WorkDir)
		assert.True(t, a.Stale())
	})
	t.Run("gone project keeps the box", func(t *testing.T) {
		f := newAgentFixture(t, true)
		a := f.start(t, "inspect")
		f.report(t, a)
		require.NoError(t, os.RemoveAll(f.request.Tree.WorkDir))
		assert.False(t, a.Stale())
	})
	for _, deny := range []bool{false, true} {
		name := "granted file"
		if deny {
			name = "denied file"
		}
		t.Run(name, func(t *testing.T) {
			f := newAgentFixture(t, true)
			path := filepath.Join(f.base, "mount-file")
			require.NoError(t, os.WriteFile(path, []byte("first"), 0o600))
			rule := sandboxpolicy.Rule{Allow: path, Mode: sandboxpolicy.ModeReadWrite}
			if deny {
				rule = sandboxpolicy.Rule{Deny: path}
			}
			f.request.Tree.Sandbox.Rules = []sandboxpolicy.Rule{rule}
			a := f.start(t, "inspect")
			f.report(t, a)
			assert.False(t, a.Stale())
			require.NoError(t, os.Remove(path))
			assert.False(t, a.Stale(), "gone single files do not cause repeated replacements")
			require.NoError(t, os.WriteFile(path+".replacement", []byte("next"), 0o600))
			require.NoError(t, os.Rename(path+".replacement", path))
			assert.True(t, a.Stale())
		})
	}
	t.Run("gone granted folder needs recreation", func(t *testing.T) {
		f := newAgentFixture(t, true)
		path := fixtureDir(t, filepath.Join(f.base, "granted-folder"))
		f.request.Tree.Sandbox.Rules = []sandboxpolicy.Rule{{Allow: path, Mode: sandboxpolicy.ModeReadWrite}}
		a := f.start(t, "inspect")
		f.report(t, a)
		require.NoError(t, os.Remove(path))
		assert.True(t, a.Stale())
	})
	t.Run("new execution socket", func(t *testing.T) {
		f := newAgentFixture(t, true)
		path := filepath.Join(f.base, "later.sock")
		cfg, err := boxPolicy(f.request.Tree)
		require.NoError(t, err)
		cfg.Policy.Entries = append(cfg.Policy.Entries, sandboxpolicy.Entry{
			Path: path, Action: sandboxpolicy.ActionDeny, Kind: sandboxpolicy.KindSocket, Optional: true,
		})
		mounts := captureMounts(cfg.Policy)
		listener, err := net.Listen("unix", path)
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, listener.Close()) })
		a := &agentProcess{mounts: mounts}
		assert.True(t, a.Stale())
	})
	t.Run("plain agent stays", func(t *testing.T) {
		f := newAgentFixture(t, false)
		a := f.start(t, "inspect")
		f.report(t, a)
		replaceFixtureDirectory(t, f.request.Tree.WorkDir)
		assert.False(t, a.Stale())
	})
	t.Run("birth time survives inode reuse", testAgentBirthTime)
}

func testAgentBirthTime(t *testing.T) {
	f := newAgentFixture(t, true)
	a := f.start(t, "exit")
	f.report(t, a)
	select {
	case <-a.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("probe did not release its box")
	}
	require.NoError(t, a.Err())
	previous := inspectMount(f.request.Tree.WorkDir)
	if previous.birth.Sec == 0 && previous.birth.Nsec == 0 {
		t.Skip("filesystem records no birth time")
	}
	for range 100 {
		replaceFixtureDirectory(t, f.request.Tree.WorkDir)
		current := inspectMount(f.request.Tree.WorkDir)
		if current.inode == previous.inode && current.major == previous.major && current.minor == previous.minor {
			require.NotEqual(t, previous.birth, current.birth)
			assert.True(t, a.Stale(), "reused inode hid a replacement with a different birth time")
			return
		}
	}
	// An inode held by a mount cannot be reused until that mount is released.
	assert.True(t, a.Stale())
	t.Log("filesystem did not reuse the original inode within 100 replacements")
}

func replaceFixtureDirectory(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.RemoveAll(path))
	require.NoError(t, os.Mkdir(path, 0o700))
}
