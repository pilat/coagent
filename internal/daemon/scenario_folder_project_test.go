package daemon

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/orchestrator"
)

func TestHarnessScenario_AFolderStartedByPathStaysAProject(t *testing.T) {
	first := newHarness(t, harnessOptions{
		dbPath: filepath.Join(t.TempDir(), "folder-project.db"), respond: trivialRespond,
	})
	first.startInboxWake()
	operator := newTestController(first.mgr).ForManager("operator")
	missing := filepath.Join(t.TempDir(), "missing")
	_, err := operator.CreateSession(first.ctx, controllerapi.SessionCreateData{WorkDir: missing})
	require.EqualError(t, err, fmt.Sprintf("directory %q does not exist", missing))
	assert.Zero(t, orchestratorSessionCount(t, first))
	dir := t.TempDir()
	id, err := operator.CreateSession(first.ctx, controllerapi.SessionCreateData{
		WorkDir: dir, Prompt: "start in this folder", Model: "fake-model",
	})
	require.NoError(t, err)
	first.waitAnswer(id, "done")
	projectID := first.session(id).ProjectID
	_, err = operator.KillSession(first.ctx, controllerapi.SessionKillData{SessionID: id})
	require.NoError(t, err)
	first.waitUntil("folder root killed", func() bool { return first.session(id).KilledAt != nil })

	second := first.restart(nil)
	second.resume()
	projects, err := newTestController(second.mgr).ForManager("operator").ListRecentProjects(second.ctx)
	require.NoError(t, err)
	var dirs []string
	for _, project := range projects.Projects {
		dirs = append(dirs, project.Path)
	}
	assert.Contains(t, dirs, dir)
	assert.NotContains(t, dirs, missing)
	caller := modeRoot(t, second)
	spawned, name, err := (orchestratorHost{s: second.mgr}).SpawnSession(second.ctx, caller, orchestrator.SpawnRequest{
		Project: filepath.Base(dir), Prompt: "work in the registered folder",
	})
	require.NoError(t, err)
	assert.Equal(t, filepath.Base(dir), name)
	assert.Equal(t, projectID, second.session(spawned).ProjectID)
	second.waitAnswer(spawned, "done")
}
