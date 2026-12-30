package configops

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestRollback_ReturnsToTheConfigThatLastStarted(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.yaml")
	service := New(path, path+".secrets")
	started := []byte("projects_root: /started\n")
	byHand := []byte("projects_root: /by-hand\n")
	require.NoError(t, os.WriteFile(path+".booted", started, 0o600))
	require.NoError(t, os.WriteFile(path, byHand, 0o600))
	staged, verdict := service.StageEdit([]byte("projects_root: /saved\n"))
	require.False(t, verdict.Failed(), verdict.Reason())
	require.False(t, service.Commit(staged, Pending{}).Failed())
	pending, err := service.LoadPending()
	require.NoError(t, err)
	outcome, err := service.ResolvePending(*pending, assert.AnError)
	require.NoError(t, err)
	assert.True(t, outcome.RolledBack)
	restored, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(started), string(restored))
	backup, err := os.ReadFile(pending.BakPath)
	require.NoError(t, err)
	assert.Equal(t, string(byHand), string(backup))
}

func TestResolvePending_ReportsARollbackThatAFailedBootCouldNotReport(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.yaml")
	service := New(path, path+".secrets")
	started := []byte("projects_root: /started\n")
	edited := []byte("projects_root: /saved\n")
	require.NoError(t, os.WriteFile(path, started, 0o600))
	require.NoError(t, os.WriteFile(path+".booted", started, 0o600))
	staged, verdict := service.StageEdit(edited)
	require.False(t, verdict.Failed(), verdict.Reason())
	require.False(t, service.Commit(staged, Pending{}).Failed())
	pending, err := service.LoadPending()
	require.NoError(t, err)
	_, err = service.ResolvePending(*pending, assert.AnError)
	require.NoError(t, err)
	// A failed fallback start leaves the marker for the next process.
	outcome, err := service.ResolvePending(*pending, nil)
	require.NoError(t, err)
	assert.True(t, outcome.RolledBack)
	refused, err := os.ReadFile(path + ".refused")
	require.NoError(t, err)
	assert.Equal(t, string(edited), string(refused))
	require.NoError(t, os.WriteFile(path, []byte("projects_root: /by-hand\n"), 0o600))
	outcome, err = service.ResolvePending(*pending, nil)
	require.NoError(t, err)
	assert.False(t, outcome.RolledBack)
}

func TestRollback_KeepsTheRefusedBytesWithPrivatePermissions(t *testing.T) {
	for _, cannotKeep := range []bool{false, true} {
		t.Run(map[bool]string{false: "kept", true: "copy refused"}[cannotKeep], func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "config.yaml")
			service := New(path, path+".secrets")
			started := []byte("# original\nprojects_root: /started\n")
			refused := []byte("# saved by hand\r\nprojects_root: /refused\r\n")
			require.NoError(t, os.WriteFile(path, started, 0o600))
			require.NoError(t, service.KeepBooted(config.RevisionOf(started)))
			require.NoError(t, os.WriteFile(path, refused, 0o600))
			if cannotKeep {
				require.NoError(t, os.Mkdir(path+".refused", 0o700))
			}
			_, err := service.ResolvePending(
				Pending{BakPath: path + ".missing", NewHash: config.RevisionOf(refused)},
				assert.AnError,
			)
			require.NoError(t, err)
			restored, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, started, restored)
			if !cannotKeep {
				data, err := service.ReadCopy(CopyRefused)
				require.NoError(t, err)
				assert.Equal(t, refused, data)
				info, err := os.Stat(path + ".refused")
				require.NoError(t, err)
				assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
			}
		})
	}
}

func TestKeepBooted_KeepsOnlyTheBytesTheLoaderParsed(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.yaml")
	service := New(path, path+".secrets")
	started := []byte("projects_root: /started\n")
	require.NoError(t, os.WriteFile(path, started, 0o600))
	require.NoError(t, service.KeepBooted(config.RevisionOf(started)))
	require.NoError(t, os.WriteFile(path, []byte("projects_root: /by-hand\n"), 0o600))
	require.NoError(t, service.KeepBooted(config.RevisionOf(started)))
	data, err := service.ReadCopy(CopyBooted)
	require.NoError(t, err)
	assert.Equal(t, started, data)
}
