package daemon

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
)

func TestControllerRejectsEverySessionOperationOnANonRoot(t *testing.T) {
	t.Parallel()
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	mgr, store := h.mgr, h.store
	ctx := context.Background()
	projectID := testProject(t, store, "/tmp/controller-owner-operations")
	alphaRecord := sessionstoretest.BareRoot(t, h.db, projectID, "model", "", nil)
	betaID, err := store.CreateSubagentSession(ctx, projectID, alphaRecord, alphaRecord, "general", "model", "")
	require.NoError(t, err)
	controller := newTestController(mgr).ForManager("alpha")
	sessions, err := controller.ListSessions(ctx)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	assert.Equal(t, alphaRecord, sessions[0].ID)
	operations := []struct {
		name string
		call func() error
	}{
		{name: "send", call: func() error {
			return controller.SendSessionMessage(ctx, controllerapi.SessionMessageData{
				SessionID: betaID, Message: "foreign",
			})
		}},
		{name: "set model", call: func() error {
			return controller.SetSessionModel(ctx, controllerapi.SessionSetModelData{
				SessionID: betaID, Model: "other",
			})
		}},
		{name: "list skills", call: func() error {
			_, listErr := controller.ListSkills(ctx, controllerapi.ConfigSkillsData{SessionID: betaID})
			return listErr
		}},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			require.ErrorContains(t, operation.call(), "is not a root session")
		})
	}
	stored := h.session(betaID)
	assert.Nil(t, stored.KilledAt)
	assert.Equal(t, "model", stored.Model)
	assert.NotContains(t, stored.Attributes, "topic")
}

func TestManager_Send(t *testing.T) {
	h, factory, ch := newMockHarness(t)
	mgr, s := h.mgr, h.store

	// Use completeAfter so Kill (which no longer cancels context) lets session finish naturally
	factory.nextSess = &mockSession{completeAfter: 200 * time.Millisecond}
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id, err := mgr.Send(ctx, pid, "hello", "", nil)
	require.NoError(t, err)
	assert.NotEmpty(t, id)

	// Session should be running
	assert.True(t, mgr.HasActiveLoop(id))

	// Kill it
	err = mgr.sendToSession(context.Background(), id, "/kill")
	require.NoError(t, err)
	ch.waitState(id, controllerapi.StateIdle)
	assert.False(t, mgr.HasActiveLoop(id))
}

func TestManager_SendToSession_PersistsWhileRunning(t *testing.T) {
	h, factory, ch := newMockHarness(t)
	mgr, s := h.mgr, h.store
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id, err := mgr.Send(ctx, pid, "init", "", nil)
	require.NoError(t, err)

	// Wait for RunDaemon to start
	ch.waitState(id, controllerapi.StateRunning)
	h.waitUntil("pending input", func() bool {
		_, err := mgr.store.(*sessionstore.Store).PeekPending(context.Background(), id)
		return errors.Is(err, sessionstore.ErrNoPendingInput)
	})
	h.waitUntil(
		"client created",
		func() bool { factory.mu.Lock(); defer factory.mu.Unlock(); return len(factory.sessions) == 1 },
	)
	factory.mu.Lock()
	require.Len(t, factory.sessions, 1, "factory should have created one session")
	mockSess := factory.sessions[0]
	factory.mu.Unlock()
	mockSess.mu.Lock()
	ran := mockSess.ran
	mockSess.mu.Unlock()
	require.True(t, ran, "RunDaemon should have been called")
	require.NoError(t, mgr.sendToSession(ctx, id, "do something"))
	pending, err := mgr.store.PeekPending(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "do something", pending.RawContent)
	mgr.Shutdown(t.Context(), 3*time.Second)
}

func TestManager_SendDuplicateWorkdir(t *testing.T) {
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	mgr, s := h.mgr, h.store
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id1, err := mgr.Send(ctx, pid, "init", "", nil)
	require.NoError(t, err)

	// Sending to the same project always creates a new session
	id2, err := mgr.Send(ctx, pid, "another", "", nil)
	require.NoError(t, err)
	assert.NotEqual(t, id1, id2)
	mgr.Shutdown(t.Context(), 3*time.Second)
}

func TestManager_InputReceivedPubSub(t *testing.T) {
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	mgr, s := h.mgr, h.store
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id, err := mgr.Send(ctx, pid, "init", "", nil)
	require.NoError(t, err)
	sub := mgr.bus.Subscribe(id)
	defer mgr.bus.Unsubscribe(id, sub)
	mgr.bus.Publish(id, false, sessionevent.Notification{
		Type:    sessionevent.NotifyInputReceived,
		Message: "hello from agent",
		Source:  "agent",
	})
	select {
	case n := <-sub:
		assert.Equal(t, sessionevent.NotifyInputReceived, n.Type)
		assert.Equal(t, "hello from agent", n.Message)
		assert.Equal(t, "agent", n.Source)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for input_received notification")
	}
	mgr.Shutdown(t.Context(), 3*time.Second)
}

func TestManager_SendToSession_AlreadyRunningUsesDurableInbox(t *testing.T) {
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	mgr, s := h.mgr, h.store
	ch := collectEvents(t, mgr.bus.SubscribeAll())
	t.Cleanup(ch.stop)
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id, err := mgr.Send(ctx, pid, "init", "", nil)
	require.NoError(t, err)
	ch.waitState(id, controllerapi.StateRunning)
	h.waitUntil("pending input", func() bool {
		_, err := mgr.store.(*sessionstore.Store).PeekPending(context.Background(), id)
		return errors.Is(err, sessionstore.ErrNoPendingInput)
	})

	// SendToSession on an already-running session — should route to inbox
	err = mgr.sendToSession(ctx, id, "steer message")
	require.NoError(t, err)
	pending, err := mgr.store.PeekPending(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "steer message", pending.RawContent)

	// Only one session should exist
	assert.True(t, mgr.HasActiveLoop(id))
	mgr.Shutdown(t.Context(), 3*time.Second)
}

func TestManager_SecondSendCreatesNewLoop(t *testing.T) {
	h, factory, ch := newMockHarness(t)
	mgr, s := h.mgr, h.store
	factory.nextSess = &mockSession{completeAfter: 50 * time.Millisecond}
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id1, err := mgr.Send(ctx, pid, "first", "", nil)
	require.NoError(t, err)
	ch.waitState(id1, controllerapi.StateIdle)

	// Second Send creates a new session with its own loop
	factory.nextSess = &mockSession{completeAfter: 50 * time.Millisecond}
	id2, err := mgr.Send(ctx, pid, "second", "", nil)
	require.NoError(t, err)
	assert.NotEqual(t, id1, id2, "should create new session")
	ch.waitState(id2, controllerapi.StateRunning)
	h.waitUntil("second client created", func() bool {
		factory.mu.Lock()
		defer factory.mu.Unlock()
		return len(factory.sessions) >= 2
	})
	factory.mu.Lock()
	sessCount := len(factory.sessions)
	factory.mu.Unlock()
	assert.GreaterOrEqual(t, sessCount, 2, "factory should have been called at least twice")
	mgr.Shutdown(t.Context(), 3*time.Second)
}

func TestManager_SendAlwaysCreatesNew(t *testing.T) {
	h, factory, ch := newMockHarness(t)
	mgr, s := h.mgr, h.store

	// First session completes quickly so Kill can work
	factory.nextSess = &mockSession{completeAfter: 100 * time.Millisecond}
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id1, err := mgr.Send(ctx, pid, "init", "", nil)
	require.NoError(t, err)
	_ = mgr.sendToSession(context.Background(), id1, "/kill")
	ch.waitState(id1, controllerapi.StateIdle)

	// Second Send to same project must create a new session, not resume
	factory.nextSess = &mockSession{completeAfter: 100 * time.Millisecond}
	id2, err := mgr.Send(ctx, pid, "init", "", nil)
	require.NoError(t, err)
	assert.NotEqual(t, id1, id2, "Send should produce a different session ID")
	ch.waitState(id2, controllerapi.StateRunning)
	mgr.Shutdown(t.Context(), 3*time.Second)
}

func TestManager_SetModel_IdleSession(t *testing.T) {
	h, factory, ch := newMockHarness(t)
	mgr, s := h.mgr, h.store

	// Session completes quickly → loop exits → session is idle
	factory.nextSess = &mockSession{completeAfter: 50 * time.Millisecond}
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id, err := mgr.Send(ctx, pid, "init", "old-model", nil)
	require.NoError(t, err)
	ch.waitState(id, controllerapi.StateIdle)
	assert.False(t, mgr.HasActiveLoop(id), "session should not be running after idle")

	// SetModel on an idle session must succeed (DB-first pattern)
	err = mgr.SetModel(context.Background(), id, "new-model", "high")
	require.NoError(t, err)

	// Verify the model was persisted in SQLite
	rec := h.session(id)
	assert.Equal(t, "new-model", rec.Model)
	assert.Equal(t, "high", rec.ReasoningLevel)
}

func TestManager_SendToSession_RejectsKilledSession(t *testing.T) {
	h, factory, ch := newMockHarness(t)
	mgr, s := h.mgr, h.store
	factory.nextSess = &mockSession{completeAfter: 50 * time.Millisecond}
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id, err := mgr.Send(ctx, pid, "init", "", nil)
	require.NoError(t, err)
	ch.waitState(id, controllerapi.StateIdle)

	// Prepare a mock for the kill's resume path
	factory.mu.Lock()
	factory.nextSess = &mockSession{completeAfter: 50 * time.Millisecond}
	factory.mu.Unlock()
	err = mgr.sendToSession(context.Background(), id, "/kill")
	require.NoError(t, err)

	// SendToSession on a killed session must return an error
	err = mgr.sendToSession(ctx, id, "should fail")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "killed")
}

// TestNewSessionSettlesTheEffortOnItsModel: a fresh session names no level, so it
// must start on its model's default — anything else is a level nobody chose.
func TestNewSessionSettlesTheEffortOnItsModel(t *testing.T) {
	provider := newSpawnEffortProvider(t)
	h := newHarness(
		t, harnessOptions{
			configure: withSpawnEffortModels(provider.url),
			clientFor: configuredClient(withSpawnEffortModels(provider.url)),
		},
	)
	h.startInboxWake()
	id, err := h.mgr.Send(h.ctx, h.projectID, "work", "parent-model", nil)
	require.NoError(t, err)
	// Matching candidate and confirmation text yields two assistant rows for one visible turn.
	h.waitUntil("answered", func() bool {
		return countAssistantReplies(h.messages(id)) == 2
	})
	h.waitUntil("session idle", func() bool { return !h.mgr.HasActiveLoop(id) })
	rec := h.session(id)
	assert.Equal(t, "high", rec.ReasoningLevel,
		"the record is all a later run reads, so it must carry the model's default")
	assert.Equal(t, "high", provider.effortFor("parent-model"),
		"a fresh session must ask for its model's default, not a clamped stand-in")
}

func TestSendSessionMessageWithARepeatedKeyAppendsOneInput(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	projectID, err := h.store.GetOrCreateProject(ctx, t.TempDir())
	require.NoError(t, err)
	root := sessionstoretest.BareRoot(t, h.db, projectID, "fake-model", "", nil)
	controller := newTestController(h.mgr).ForManager("alpha")
	for _, key := range []string{"k1", "k1", "k2"} {
		require.NoError(t, controller.SendSessionMessage(ctx, controllerapi.SessionMessageData{
			SessionID: root, Message: "hello", IdempotencyKey: key,
		}))
	}
	for _, key := range []string{"user:alpha:k1", "user:alpha:k2"} {
		var count int
		require.NoError(t, h.db.QueryRowContext(ctx,
			"SELECT count(*) FROM session_inbox WHERE session_id = ? AND delivery_key = ?", root, key).Scan(&count))
		assert.Equal(t, 1, count)
	}
	var count int
	require.NoError(t, h.db.QueryRowContext(ctx,
		"SELECT count(*) FROM session_inbox WHERE session_id = ?", root).Scan(&count))
	assert.Equal(t, 2, count)
}

func TestRepeatedKeyedStatusAnswersOnce(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	projectID, err := h.store.GetOrCreateProject(ctx, t.TempDir())
	require.NoError(t, err)
	root := sessionstoretest.BareRoot(t, h.db, projectID, "fake-model", "", nil)
	controller := newTestController(h.mgr).ForManager("alpha")
	for _, key := range []string{"s1", "s1", "s2"} {
		require.NoError(t, controller.SendSessionMessage(ctx, controllerapi.SessionMessageData{
			SessionID: root, Message: "/status", IdempotencyKey: key,
		}))
	}
	var count int
	require.NoError(t, h.db.QueryRowContext(ctx,
		"SELECT count(*) FROM session_outbox WHERE session_id = ? AND type = 'message'", root).Scan(&count))
	assert.Equal(t, 2, count)
}

func TestSendSessionMessageFollowsOwnedReplacement(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	mgr, store := h.mgr, h.store
	projectID, err := store.GetOrCreateProject(ctx, t.TempDir())
	require.NoError(t, err)
	old := sessionstoretest.BareRoot(t, h.db, projectID, "fake-model", "", nil)
	newID, err := mgr.clear(ctx, lifecycleInput(ctx, t, mgr, old, "/clear"))
	require.NoError(t, err)
	controller := newTestController(mgr).ForManager("cli")
	err = controller.SendSessionMessage(ctx, controllerapi.SessionMessageData{
		SessionID: old, Message: "racing clear",
	})
	require.NoError(t, err)
	input, err := store.PeekPending(ctx, newID)
	require.NoError(t, err)
	assert.Equal(t, newID, input.SessionID)
	assert.Equal(t, "racing clear", input.RawContent)
}

func (h *harness) liveSession(sessionID int64) *session.Session {
	rs, ok := h.mgr.runners.load(sessionID)
	if !ok {
		return nil
	}
	return rs.Service()
}

func countAssistantReplies(msgs []llmwire.Message) int {
	count := 0
	for _, m := range msgs {
		if m.Role == llmwire.RoleAssistant && m.Content != "" {
			count++
		}
	}
	return count
}

func hasSessionErrorNotice(events []controllerapi.SessionNotification) bool {
	for _, e := range events {
		if e.Notification.Type == sessionevent.NotifyMessage &&
			strings.Contains(e.Notification.Message, "Session error") {
			return true
		}
	}
	return false
}
