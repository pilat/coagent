package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/projectpath"
	"github.com/pilat/coagent/internal/sessionwire"
)

const oldWorktreesDirName = "worktrees"

func endRowCounts(t *testing.T, h *harness, target int64) [2]int {
	t.Helper()
	var counts [2]int
	require.NoError(t, h.db.QueryRowContext(h.ctx, `SELECT
		(SELECT COUNT(*) FROM session_inbox WHERE session_id = ?),
		(SELECT COUNT(*) FROM session_outbox WHERE session_id = ?)`, target, target).Scan(&counts[0], &counts[1]))
	return counts
}

func clearScenarioRoot(t *testing.T, h *harness, target int64) int64 {
	t.Helper()
	h.say(target, "/clear")
	var replacement int64
	h.waitUntil("root replacement", func() bool {
		var err error
		replacement, err = h.store.ResolveReplacement(h.ctx, target)
		return err == nil && replacement != target
	})
	h.waitUntil("replacement clear notice", func() bool {
		return h.countOutbox(replacement, func(content string) bool { return content == "Session cleared." }) == 1 &&
			h.session(target).KilledAt != nil && !h.mgr.HasActiveLoop(target)
	})
	return replacement
}

func waitSettledAnswer(t *testing.T, h *harness, target int64, answer string) {
	t.Helper()
	h.waitAnswer(target, answer)
	unlock, err := h.mgr.lockSessionTree(h.ctx, target)
	require.NoError(t, err)
	unlock()
}

func newAppModelHarness(t *testing.T) *harness {
	t.Helper()
	root := t.TempDir()
	return newHarness(t, harnessOptions{
		respond: trivialRespond,
		configure: func(cfg *config.Config) {
			cfg.WorkDir = filepath.Join(root, "initial")
			require.NoError(t, os.MkdirAll(cfg.WorkDir, 0o755))
			cfg.UnifiedConfig = &config.UnifiedConfig{
				ProjectsRoot: root + "/.",
				Models: []config.ModelEntry{
					{
						ID:            "fake-model",
						ContextWindow: 200000,
						Reasoning: &config.ReasoningSpec{
							Supported: true, NativeEffort: true, Efforts: []string{"low", "high"},
						},
						EffortLevels:  []string{"low", "high"},
						DefaultEffort: "high",
					},
					{
						ID:            "fast",
						Tags:          []string{"fast"},
						ContextWindow: 200000,
						Reasoning: &config.ReasoningSpec{
							Supported: true, NativeEffort: true, Efforts: []string{"low", "medium"},
						},
						EffortLevels:  []string{"low", "medium"},
						DefaultEffort: "low",
					},
					{
						ID:            "deep",
						Tags:          []string{"deep"},
						ContextWindow: 200000,
					},
					{
						ID:            "plain",
						ContextWindow: 200000,
						Reasoning: &config.ReasoningSpec{
							Supported: true, NativeEffort: true, Efforts: []string{"low"},
						},
						EffortLevels:  []string{"low"},
						DefaultEffort: "low",
					},
				},
			}
		},
	})
}

func registerScenarioProject(t *testing.T, h *harness, name string) (int64, string) {
	t.Helper()
	path := filepath.Join(projectpath.ResolveRoot(h.mgr.config.UnifiedConfig), filepath.Base(t.TempDir()))
	require.NoError(t, os.MkdirAll(path, 0o755))
	result, err := h.db.ExecContext(h.ctx, "INSERT INTO projects (work_dir, name) VALUES (?, ?)", path, name)
	require.NoError(t, err)
	id, err := result.LastInsertId()
	require.NoError(t, err)
	return id, path
}

func newAppHarness(t *testing.T, responses ...func(string, []llmwire.Message) *llmwire.Response) *harness {
	t.Helper()
	root := t.TempDir()
	respond := trivialRespond
	if len(responses) > 0 {
		respond = responses[0]
	}
	return newHarness(t, harnessOptions{respond: respond, configure: func(cfg *config.Config) {
		cfg.WorkDir = filepath.Join(root, "initial")
		require.NoError(t, os.MkdirAll(cfg.WorkDir, 0o755))
		cfg.UnifiedConfig = &config.UnifiedConfig{ProjectsRoot: root + "/."}
	}})
}

func scenarioSessionCount(t *testing.T, h *harness) int {
	t.Helper()
	var rows int
	require.NoError(t, h.db.QueryRowContext(h.ctx, "SELECT count(*) FROM sessions").Scan(&rows))
	return rows
}

func fireScenarioBudget(t *testing.T, h *harness, id int64) {
	t.Helper()
	limit := 1.0
	armed, err := h.store.Arm(
		h.ctx,
		budget.Mutation{RootSessionID: id, InputID: 1, CostLimitUSD: &limit, Receipt: "armed"},
	)
	require.NoError(t, err)
	_, _, err = h.store.FireBudget(h.ctx, id, armed.Generation, "cost", 2, "checkpoint")
	require.NoError(t, err)
	require.NoError(t, h.store.UpdateSessionStatus(h.ctx, id, sessionwire.SessionStatusStopped))
}
