package daemon

import (
	"context"
	"maps"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

// transcriptLoads counts full transcript loads, the cost the idle-parts cache exists to avoid.
type transcriptLoads struct {
	Store
	loads atomic.Int32
}

func (s *transcriptLoads) LoadActiveMessages(ctx context.Context, id int64) ([]*transcript.Message, error) {
	s.loads.Add(1)
	return s.Store.LoadActiveMessages(ctx, id)
}

func statusTestHarness(t *testing.T) *harness {
	t.Helper()
	return newHarness(t, harnessOptions{respond: trivialRespond, configure: func(cfg *config.Config) {
		cfg.UnifiedConfig = &config.UnifiedConfig{
			Models: []config.ModelEntry{{ID: "fake-model", ContextWindow: 200000}},
		}
	}})
}

// An idle root's conversation parts are reused while its transcript is unchanged and recomputed after an
// append, a compaction or /clear; a caller changing the returned parts cannot corrupt the next read.
func TestSessionStatus_IdlePartsFollowTheTranscript(t *testing.T) {
	h := statusTestHarness(t)
	rootID := h.ask("hello there", "done")
	loads := &transcriptLoads{Store: h.mgr.store}
	h.mgr.store = loads
	status := func(id int64) *controllerapi.ContextUsageInfo {
		t.Helper()
		info, err := h.mgr.SessionStatus(h.ctx, id)
		require.NoError(t, err)
		require.NotNil(t, info.Context)
		return info.Context
	}

	first := status(rootID)
	assert.False(t, first.Live)
	assert.EqualValues(t, 1, loads.loads.Load())
	assert.Positive(t, first.Parts[controllerapi.ContextPartUser])
	assert.Positive(t, first.Parts[controllerapi.ContextPartAssistant])
	assert.Positive(t, first.Parts[controllerapi.ContextPartSystemPrompt], "the runner remembered its overhead")
	assert.Positive(t, first.Parts[controllerapi.ContextPartTools])
	require.NotNil(t, first.RememberedAt)
	assert.NotContains(t, first.Parts, controllerapi.ContextPartRemainder)
	assert.Equal(t, 200000, first.Window)
	assert.Equal(t, first.Window-first.OutputReserve, first.CompactionAt)
	want := maps.Clone(first.Parts)

	first.Parts[controllerapi.ContextPartUser] = 1 << 30
	delete(first.Parts, controllerapi.ContextPartAssistant)
	reused := status(rootID)
	assert.EqualValues(t, 1, loads.loads.Load(), "an unchanged transcript is not reloaded")
	assert.Equal(t, want, reused.Parts, "a caller's change to returned parts does not reach the cache")

	_, err := h.store.Commit(h.ctx, sessionwire.Commit{SessionID: rootID, Messages: []*transcript.Message{{
		Role: llmwire.RoleAssistant, Content: "a much longer assistant answer that adds to the estimate",
	}}})
	require.NoError(t, err)
	appended := status(rootID)
	assert.EqualValues(t, 2, loads.loads.Load(), "an append is recomputed")
	assert.Greater(t, appended.Parts[controllerapi.ContextPartAssistant], want[controllerapi.ContextPartAssistant])

	_, err = h.db.ExecContext(h.ctx, `UPDATE messages SET compacted_at = CURRENT_TIMESTAMP
		WHERE id = (SELECT MIN(id) FROM messages WHERE session_id = ? AND role = 'user')`, rootID)
	require.NoError(t, err)
	compacted := status(rootID)
	assert.EqualValues(t, 3, loads.loads.Load(), "a compaction is recomputed")
	assert.Less(t, compacted.Parts[controllerapi.ContextPartUser], appended.Parts[controllerapi.ContextPartUser])

	h.say(rootID, "/clear")
	var successor int64
	h.waitUntil("clear replacement", func() bool {
		successor, err = h.store.ResolveReplacement(h.ctx, rootID)
		return err == nil && successor != rootID && !h.mgr.HasActiveLoop(successor)
	})
	info, err := h.mgr.SessionStatus(h.ctx, successor)
	require.NoError(t, err)
	if info.Context != nil {
		assert.Zero(t, info.Context.Parts[controllerapi.ContextPartUser], "a cleared root carries no conversation")
		assert.Zero(t, info.Context.Parts[controllerapi.ContextPartAssistant])
	}
}

// A root never recorded reports the measured request minus its conversation as one remainder part.
func TestSessionStatus_NeverRememberedOverheadIsTheRemainder(t *testing.T) {
	h := statusTestHarness(t)
	rootID := h.createRoot(nil)
	_, err := h.store.Commit(h.ctx, sessionwire.Commit{SessionID: rootID, Messages: []*transcript.Message{
		{Role: llmwire.RoleUser, Content: "question"}, {Role: llmwire.RoleAssistant, Content: "answer"},
	}})
	require.NoError(t, err)
	_, err = h.db.ExecContext(h.ctx, `UPDATE sessions SET context_baseline_model = 'fake-model',
		context_baseline_prompt_tokens = 5000, context_baseline_message_count = 2 WHERE id = ?`, rootID)
	require.NoError(t, err)

	info, err := h.mgr.SessionStatus(h.ctx, rootID)
	require.NoError(t, err)
	require.NotNil(t, info.Context)
	assert.Equal(t, 5000, info.Context.Used, "the last measured request is the figure")
	assert.False(t, info.Context.Approximate)
	assert.Nil(t, info.Context.RememberedAt)
	conversation := info.Context.Parts[controllerapi.ContextPartUser] + info.Context.Parts[controllerapi.ContextPartAssistant]
	assert.Equal(t, 5000-conversation, info.Context.Parts[controllerapi.ContextPartRemainder])
	assert.NotContains(t, info.Context.Parts, controllerapi.ContextPartSystemPrompt)

	_, err = h.db.ExecContext(h.ctx, `UPDATE sessions SET context_baseline_prompt_tokens = 1 WHERE id = ?`, rootID)
	require.NoError(t, err)
	info, err = h.mgr.SessionStatus(h.ctx, rootID)
	require.NoError(t, err)
	assert.Zero(t, info.Context.Parts[controllerapi.ContextPartRemainder], "never negative")

	empty := h.createRoot(nil)
	info, err = h.mgr.SessionStatus(h.ctx, empty)
	require.NoError(t, err)
	assert.Nil(t, info.Context, "nothing measured and nothing in context")
}

// A root left on a removed model reports the model it runs on, its window and measurement, and says so in text.
func TestSessionStatus_RemovedModelShowsTheModelItRunsOn(t *testing.T) {
	respond := func(string, []llmwire.Message) *llmwire.Response {
		return &llmwire.Response{Text: "done", Usage: &llmwire.MessageUsage{PromptTokens: 4321}}
	}
	h := newHarness(t, harnessOptions{respond: respond, configure: func(cfg *config.Config) {
		cfg.UnifiedConfig = &config.UnifiedConfig{
			Models: []config.ModelEntry{{ID: "fake-model", ContextWindow: 200000}},
		}
	}})
	rootID := sessionstoretest.BareRoot(t, h.db, h.projectID, "removed-model", "", nil)
	_, err := h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID: rootID, Source: sessionwire.InputSourceUser, Content: "hello there",
	})
	require.NoError(t, err)
	h.resume()
	h.waitAnswer(rootID, "done")

	info, err := h.mgr.SessionStatus(h.ctx, rootID)
	require.NoError(t, err)
	assert.Equal(t, "fake-model", info.Environment.Model)
	require.NotNil(t, info.Context, "the window is the running model's")
	assert.Equal(t, 200000, info.Context.Window)
	assert.Equal(t, 4321, info.Context.Used, "the measurement taken on the running model applies")
	assert.False(t, info.Context.Approximate)

	text, err := h.mgr.currentStatus(h.ctx, rootID)
	require.NoError(t, err)
	assert.Contains(t, text, "`fake-model` (recorded model `removed-model` is no longer configured)")
	assert.Equal(t, "removed-model", h.session(rootID).Model, "the record keeps the operator's choice")
}

// The environment carries the branch its work dir has checked out, read on each call; a non-git dir has none.
func TestSessionStatus_EnvironmentCarriesTheWorkDirBranch(t *testing.T) {
	h := statusTestHarness(t)
	h.mgr.build.GitClient = git.New()
	plain := h.createRoot(nil)

	info, err := h.mgr.SessionStatus(h.ctx, plain)
	require.NoError(t, err)
	assert.Empty(t, info.Environment.Branch, "not a git work tree")

	repo := t.TempDir()
	orchestratorGit(t, repo, "init", "-q", "-b", "feature/status")
	tracked := sessionstoretest.BareRoot(t, h.db, testProject(t, h.store, repo), "fake-model", "", nil)

	info, err = h.mgr.SessionStatus(h.ctx, tracked)
	require.NoError(t, err)
	assert.Equal(t, repo, info.Environment.WorkDir)
	assert.Equal(t, "feature/status", info.Environment.Branch)

	orchestratorGit(t, repo, "checkout", "-q", "-b", "next")
	info, err = h.mgr.SessionStatus(h.ctx, tracked)
	require.NoError(t, err)
	assert.Equal(t, "next", info.Environment.Branch, "a switch shows on the next read")
}
