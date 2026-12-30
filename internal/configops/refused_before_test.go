package configops

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestResolvePending_AnOldRefusedCopyDoesNotDescribeANewApply(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.yaml")
	service := New(path, path+".secrets")
	started := []byte("projects_root: /started\n")
	edited := []byte("projects_root: /saved\n")
	require.NoError(t, os.WriteFile(path, started, 0o600))
	require.NoError(t, service.KeepBooted(config.RevisionOf(started)))
	staged, verdict := service.StageEdit(edited)
	require.False(t, verdict.Failed(), verdict.Reason())
	require.False(t, service.Commit(staged, Pending{}).Failed())
	first, err := service.LoadPending()
	require.NoError(t, err)
	outcome, err := service.ResolvePending(*first, assert.AnError)
	require.NoError(t, err)
	assert.True(t, outcome.RolledBack)
	require.NoError(t, service.ClearPending(*first))
	refused, err := os.Stat(path + ".refused")
	require.NoError(t, err)
	require.False(t, service.Commit(staged, Pending{}).Failed())
	second, err := service.LoadPending()
	require.NoError(t, err)
	marker := service.(*svc).markerPath()
	later := refused.ModTime().Add(time.Second)
	require.NoError(t, os.Chtimes(marker, later, later))
	require.NoError(t, os.WriteFile(path, started, 0o600))
	outcome, err = service.ResolvePending(*second, nil)
	require.NoError(t, err)
	assert.False(t, outcome.RolledBack)
	assert.Contains(t, outcome.Verdict.Reason(), "config unchanged")
}

func TestResolvePending_EqualMarkerAndRefusedTimesStillReportTheRollback(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.yaml")
	service := New(path, path+".secrets")
	started := []byte("projects_root: /started\n")
	edited := []byte("projects_root: /saved\n")
	require.NoError(t, os.WriteFile(path, started, 0o600))
	require.NoError(t, service.KeepBooted(config.RevisionOf(started)))
	staged, verdict := service.StageEdit(edited)
	require.False(t, verdict.Failed(), verdict.Reason())
	require.False(t, service.Commit(staged, Pending{}).Failed())
	pending, err := service.LoadPending()
	require.NoError(t, err)
	outcome, err := service.ResolvePending(*pending, assert.AnError)
	require.NoError(t, err)
	assert.True(t, outcome.RolledBack)
	marker, err := os.Stat(service.(*svc).markerPath())
	require.NoError(t, err)
	require.NoError(t, os.Chtimes(path+".refused", marker.ModTime(), marker.ModTime()))
	outcome, err = service.ResolvePending(*pending, nil)
	require.NoError(t, err)
	assert.True(t, outcome.RolledBack)
}
