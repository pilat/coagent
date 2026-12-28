package configops

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type redirectedConfigFixture struct {
	fixture *fixture
	staged  *Staged
	outside string
}

func TestCommit_RefusesASecondConfigLink(t *testing.T) {
	for _, test := range []struct {
		name   string
		commit bool
		folder bool
	}{
		{name: "stage/file"},
		{name: "stage/folder", folder: true},
		{name: "commit/file", commit: true},
		{name: "commit/folder", commit: true, folder: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			f := newRedirectedConfigFixture(t, test.folder)
			var verdict Verdict
			if test.commit {
				verdict = f.fixture.svc.Commit(f.staged, Pending{})
			} else {
				staged, rejected := f.fixture.svc.StageDocument(f.staged.Data)
				assert.Nil(t, staged)
				verdict = rejected
			}

			assert.True(t, verdict.Failed(), "a second config link must be refused")
			assert.Contains(t, verdict.Reason(), f.outside, "the refusal must name the real path")
			assertFileContent(t, f.outside, "private host file\n")
			assert.NoFileExists(t, markerFile(f.fixture))
			assert.Empty(t, backupNames(t, f.fixture.configPath))
		})
	}
}

func TestReadDocument_FollowsOneLink(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	f := newFixture(t, "", "")
	target := filepath.Join(t.TempDir(), "operator-config.yaml")
	want := []byte("operator document\n")
	require.NoError(t, os.WriteFile(target, want, 0o600))
	require.NoError(t, os.Symlink(target, f.configPath))
	got, err := f.svc.ReadDocument()
	require.NoError(t, err)
	assert.Equal(t, want, got)
	outside := filepath.Join(t.TempDir(), "outside.yaml")
	require.NoError(t, os.WriteFile(outside, []byte("outside document\n"), 0o600))
	require.NoError(t, os.Rename(target, target+".saved"))
	require.NoError(t, os.Symlink(outside, target))
	got, err = f.svc.ReadDocument()
	require.ErrorContains(t, err, "leads through a link that is not followed")
	assert.Empty(t, got)
}

func TestCommit_RefusesALinkedPipe(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	f := newFixture(t, baseConfig, baseSecrets)
	staged := f.stageDocument(t, baseConfig)
	pipe := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, syscall.Mkfifo(pipe, 0o600))
	require.NoError(t, os.Rename(f.configPath, f.configPath+".original"))
	require.NoError(t, os.Symlink(pipe, f.configPath))
	done := make(chan Verdict, 1)
	go func() { done <- f.svc.Commit(staged, Pending{}) }()
	select {
	case verdict := <-done:
		require.True(t, verdict.Failed())
		assert.Contains(t, verdict.Reason(), "not a regular file")
		assert.NoFileExists(t, markerFile(f))
	case <-time.After(3 * time.Second):
		t.Fatal("committing a linked pipe blocked")
	}
}

func newRedirectedConfigFixture(t *testing.T, folder bool) redirectedConfigFixture {
	t.Helper()
	f := newFixture(t, baseConfig, baseSecrets)
	project := filepath.Join(t.TempDir(), "dotfiles")
	require.NoError(t, os.Mkdir(project, 0o700))
	target := filepath.Join(project, "config.yaml")
	require.NoError(t, os.Rename(f.configPath, target))
	require.NoError(t, os.Symlink(target, f.configPath))
	staged := f.stageDocument(t, baseConfig+"\n# edited configuration\n")
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "config.yaml")
	require.NoError(t, os.WriteFile(outside, []byte("private host file\n"), 0o600))
	if folder {
		require.NoError(t, os.Rename(project, project+".saved"))
		require.NoError(t, os.Symlink(outsideDir, project))
	} else {
		require.NoError(t, os.Rename(target, target+".saved"))
		require.NoError(t, os.Symlink(outside, target))
	}

	return redirectedConfigFixture{fixture: f, staged: staged, outside: outside}
}
