package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/subagent"
)

func TestHumanRootOpensWithItsProject(t *testing.T) {
	path := t.TempDir()
	h := newHarness(t, harnessOptions{respond: trivialRespond, configure: func(cfg *config.Config) {
		cfg.UnifiedConfig = &config.UnifiedConfig{ProjectsRoot: t.TempDir()}
	}})
	_, err := h.store.GetOrCreateProject(h.ctx, path)
	require.NoError(t, err)
	id, err := newTestController(h.mgr).ForManager("telegram").CreateSession(h.ctx, controllerapi.SessionCreateData{
		WorkDir: path, Attributes: map[string]any{"channel": "telegram"},
	})
	require.NoError(t, err)
	record := h.session(id)
	assert.NotContains(t, record.Attributes, "manager_id")
	assert.Equal(t, "telegram", record.Attributes["channel"])
	assert.Nil(t, record.KilledAt)
	name, err := h.store.GetProjectName(h.ctx, record.ProjectID)
	require.NoError(t, err)
	assert.Equal(t, filepath.Base(path), name)
	workDir, err := h.store.GetProjectWorkDir(h.ctx, record.ProjectID)
	require.NoError(t, err)
	assert.Equal(t, path, workDir)
	var openedName, openedDir string
	require.NoError(t, h.db.QueryRowContext(h.ctx, `
		SELECT json_extract(attributes,'$.name'), json_extract(attributes,'$.work_dir') FROM session_outbox
		WHERE session_id = ? AND type = 'session_opened'`, id).Scan(&openedName, &openedDir))
	assert.Equal(t, name, openedName)
	assert.Equal(t, path, openedDir)
	var rows int
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		"SELECT count(*) FROM session_outbox WHERE session_id = ? AND type = 'session_opened'", id).Scan(&rows))
	assert.Equal(t, 1, rows)
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		"SELECT count(*) FROM session_inbox WHERE session_id = ?", id).Scan(&rows))
	assert.Zero(t, rows)
}

func TestHumanRootThatCannotStartIsKilled(t *testing.T) {
	path := t.TempDir()
	h := newHarness(t, harnessOptions{
		respond: trivialRespond,
		links:   func(inner subagent.Store) subagent.Store { return failingLinkReads{Store: inner} },
		configure: func(cfg *config.Config) {
			cfg.UnifiedConfig = &config.UnifiedConfig{ProjectsRoot: t.TempDir()}
		},
	})
	_, err := h.store.GetOrCreateProject(h.ctx, path)
	require.NoError(t, err)
	id, err := newTestController(h.mgr).ForManager("telegram").CreateSession(h.ctx, controllerapi.SessionCreateData{
		WorkDir: path, Attributes: map[string]any{"channel": "telegram"},
	})
	require.ErrorIs(t, err, errLinkRead)
	assert.Zero(t, id)
	var killed bool
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		"SELECT killed_at IS NOT NULL FROM sessions ORDER BY id DESC LIMIT 1").Scan(&killed))
	assert.True(t, killed)
}

func TestRootCreationRefusalsStayExact(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	path := filepath.Join(t.TempDir(), "a:b")
	require.NoError(t, os.MkdirAll(path, 0o755))
	before := orchestratorSessionCount(t, h)
	_, err := newTestController(h.mgr).ForManager("telegram").CreateSession(h.ctx, controllerapi.SessionCreateData{
		WorkDir: path, Attributes: map[string]any{"channel": "telegram"},
	})
	require.EqualError(
		t,
		err,
		`resolve project: get project: resolve project: project directory name "a:b" is reserved`,
	)
	assert.Equal(t, before, orchestratorSessionCount(t, h))
	var rows int
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		"SELECT count(*) FROM projects WHERE work_dir = ?", path).Scan(&rows))
	assert.Zero(t, rows)
}

func TestRootFirstInputStartsTheEpisodeAsBefore(t *testing.T) {
	for _, test := range []struct {
		prompt  string
		started bool
	}{
		{prompt: "fix login 500", started: true},
		{prompt: "/compactx", started: true},
		{prompt: "/status"},
		{prompt: "  /status  "},
		{prompt: "/help"},
		{prompt: "/schedules"},
		{prompt: "/compact"},
		{prompt: "/compact keep the tests"},
		{prompt: "/stop"},
		{prompt: "/clear"},
		{prompt: "/kill"},
	} {
		t.Run(test.prompt, func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond, configure: func(cfg *config.Config) {
				cfg.UnifiedConfig = &config.UnifiedConfig{ProjectsRoot: t.TempDir()}
			}})
			id, err := h.mgr.Send(h.ctx, h.projectID, test.prompt, "fake-model", nil)
			require.NoError(t, err)
			var started bool
			require.NoError(t, h.db.QueryRowContext(h.ctx,
				"SELECT episode_started_at IS NOT NULL FROM sessions WHERE id = ?", id).Scan(&started))
			assert.Equal(t, test.started, started)
			var source, raw string
			require.NoError(t, h.db.QueryRowContext(h.ctx, `
				SELECT source, raw_content FROM session_inbox
				WHERE session_id = ? ORDER BY id LIMIT 1`, id).Scan(&source, &raw))
			assert.Equal(t, "user", source)
			assert.Equal(t, test.prompt, raw)
			if test.prompt == "fix login 500" {
				assert.Equal(t, test.prompt, h.session(id).Attributes[controllerapi.SessionAttributeTitle])
			} else if !test.started {
				assert.NotContains(t, h.session(id).Attributes, controllerapi.SessionAttributeTitle)
			}
		})
	}
}
