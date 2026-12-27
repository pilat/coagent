package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

func TestDeliverCompletionLogsRejectedParent(t *testing.T) {
	t.Parallel()
	killedAt := time.Now()
	sessions := &childStateSessionStore{record: &sessionwire.SessionRecord{KilledAt: &killedAt}}
	manager := &Service{store: sessions, links: rejectingCompletionTransactions{}}
	core, logs := observer.New(zap.ErrorLevel)
	ctx := logger.ToContext(t.Context(), zap.New(core))
	manager.deliverCompletionToParent(ctx, subagent.Link{ParentID: 7, ChildID: 8, ActivationSeq: 1, Blocking: true})
	entries := logs.FilterMessage("deliver_completion_dropped").All()
	require.Len(t, entries, 1)
	assert.Equal(t, int64(8), entries[0].ContextMap()["child"])
	assert.Equal(t, int64(7), entries[0].ContextMap()["parent"])
}

func TestCompletionContentIncludesPersistedIteration(t *testing.T) {
	t.Parallel()
	manager := &Service{store: &childStateSessionStore{record: &sessionwire.SessionRecord{ID: 8, Iteration: 4}}}
	content := manager.completionContent(t.Context(), subagent.Link{
		ChildID: 8, State: sessionwire.SubagentStateCompleted, Outcome: sessionwire.SubagentOutcomeCompleted,
	})
	assert.Contains(t, content, "(4 iterations)")
}

func TestPendingExternalCallsRetainsAtomicChildHandoff(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "handoff.db")
	h := newHarness(t, harnessOptions{dbPath: dbPath, respond: trivialRespond})
	sessions, links := h.store, h.links
	projectID := testProject(t, sessions, t.TempDir())
	parent := sessionstoretest.BareRoot(t, h.db, projectID, "fake-model", "", nil)
	encoded, err := json.Marshal([]llmwire.ToolCall{{ID: taskCallID, Name: tool.IDTask}})
	require.NoError(t, err)
	_, err = sessions.Commit(ctx, sessionwire.Commit{
		SessionID: parent,
		Messages:  []*transcript.Message{{Role: llmwire.RoleAssistant, ToolCalls: encoded}},
	})
	require.NoError(t, err)
	childID, err := links.Create(ctx, subagent.Create{
		ProjectID: projectID, ParentID: parent, RootID: parent,
		AgentType: "general", Model: "fake-model", TaskCallID: taskCallID,
		Blocking: true, Depth: 1, State: sessionwire.SubagentStateSpawned,
	})
	require.NoError(t, err)
	finalized, err := links.Finalize(ctx, childID, false)
	require.NoError(t, err)
	require.NotNil(t, finalized)
	link, err := links.GetLink(ctx, childID)
	require.NoError(t, err)
	require.NotNil(t, link)
	handoff := &deliveringChildLinks{Store: links, link: *link}
	h.mgr.links = handoff
	manager := h.mgr
	owners, err := manager.callOwners(ctx, parent)
	require.NoError(t, err)
	require.True(t, handoff.delivered)
	require.Equal(t, map[string]string{taskCallID: tool.IDTask}, owners)
	pendingLinks, err := links.ListPendingChildLinks(ctx, parent)
	require.NoError(t, err)
	require.Empty(t, pendingLinks)
	pendingInputs, err := sessions.ListPending(ctx, parent)
	require.NoError(t, err)
	require.Len(t, pendingInputs, 1)
	require.Equal(t, sessionwire.InputSourceCallResult, pendingInputs[0].Source)
	require.Equal(t, taskCallID, pendingInputs[0].Attributes["call_id"])
	require.Equal(t, tool.IDTask, pendingInputs[0].Attributes["tool_id"])
}

func TestFollowUpAcceptedBeforeTerminalBoundaryStaysInSameActivation(t *testing.T) {
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	ctx := h.ctx
	mgr := h.mgr
	projectID := h.projectID
	parent := h.createRoot(nil)
	childID := createBackgroundChild(t, mgr, projectID, parent)

	// Keep the accepted child parked so the test can place finalization exactly
	// after the durable enqueue and before any runner promotes the input.
	for i := range maxChildren {
		require.True(t, mgr.runners.tryAdmit(true, int64(10_000+i)))
		defer mgr.runners.release(true, int64(10_000+i))
	}
	h.followUp(parent, childID, "one more question")
	finalizeTestChild(ctx, t, mgr, childID)
	link, err := mgr.links.GetLink(ctx, childID)
	require.NoError(t, err)
	require.NotNil(t, link)
	assert.False(t, link.Terminal(), "accepted input wins the activation boundary")
	pending, err := mgr.store.PeekPending(ctx, childID)
	require.NoError(t, err)
	assert.Equal(t, "one more question", pending.RawContent)
	h.requireRoundsAgree(childID)
	info := h.subagentOf(parent, childID)
	require.Len(t, info.Rounds, 1, "the follow-up joined the open round")
	assert.Empty(t, info.Rounds[0].End)
	assert.Equal(t, controllerapi.SubagentQueued, info.State, "queued only while its runner waits for a slot")
}

func TestTerminalChildDeliversPreviousOutcomeBeforeRearm(t *testing.T) {
	h := newHarness(t, harnessOptions{configure: withTestModels, clientFor: (&mockFactory{}).client})
	ctx := h.ctx
	mgr, projects := h.mgr, h.store
	projectID := h.projectID
	parent := h.createRoot(nil)
	childID := createBackgroundChild(t, mgr, projectID, parent)
	require.NoError(
		t,
		seedTerminalChild(
			ctx,
			projects,
			childID,
			sessionwire.SubagentStateCompleted,
			"first outcome",
			sessionwire.SubagentOutcomeCompleted,
		),
	)
	require.NoError(t, mgr.store.UpdateSessionStatus(ctx, childID, sessionwire.SessionStatusCompleted))
	mgr.startWake()
	h.followUp(parent, childID, "follow-up after completion")
	h.waitUntil("prior outcome delivered", func() bool {
		link, linkErr := mgr.links.GetLink(ctx, childID)
		if linkErr != nil || link == nil || link.State != sessionwire.SubagentStateRunning || link.DeliveredAt != 0 {
			return false
		}
		messages, msgErr := mgr.store.LoadActiveMessages(ctx, parent)
		if msgErr != nil {
			return false
		}
		for _, message := range messages {
			if message.Role == "user" &&
				containsAll(message.Content, "<subagent_completion>", "first outcome", "outcome: completed") {
				return true
			}
		}
		return false
	})
	mgr.Shutdown(t.Context(), 3*time.Second)

	// The follow-up that raced terminalization opened round 2 only after round 1 was delivered.
	h.requireRoundsAgree(childID)
	info := h.subagentOf(parent, childID)
	require.Len(t, info.Rounds, 2)
	assert.Equal(t, controllerapi.RoundEndCompleted, info.Rounds[0].End)
	assert.NotNil(t, info.Rounds[0].DeliveredAt)
	assert.Equal(t, controllerapi.RoundStartFollowUp, info.Rounds[1].Start)
	var opening string
	require.NoError(t, h.db.QueryRowContext(ctx, `SELECT input.raw_content FROM subagent_rounds r
		JOIN session_inbox input ON input.id = r.start_input_id WHERE r.child_id = ? AND r.seq = 2`, childID).
		Scan(&opening))
	assert.Equal(t, "follow-up after completion", opening)
}

type childStateSessionStore struct {
	Store
	record *sessionwire.SessionRecord
}

func (s *childStateSessionStore) GetSession(context.Context, int64) (*sessionwire.SessionRecord, error) {
	return s.record, nil
}

type deliveringChildLinks struct {
	subagent.Store
	link      subagent.Link
	delivered bool
}

func (s *deliveringChildLinks) ListPendingChildLinks(ctx context.Context, parentID int64) ([]subagent.Link, error) {
	if parentID == s.link.ParentID && !s.delivered {
		won, err := s.DeliverCompletion(ctx, s.link, "child finished during ownership capture")
		if err != nil {
			return nil, fmt.Errorf("deliver ownership handoff: %w", err)
		}
		if !won {
			return nil, fmt.Errorf("ownership handoff did not commit for child %d", s.link.ChildID)
		}
		s.delivered = true
	}
	links, err := s.Store.ListPendingChildLinks(ctx, parentID)
	if err != nil {
		return nil, fmt.Errorf("read handed-off child links: %w", err)
	}
	return links, nil
}

type rejectingCompletionTransactions struct {
	subagent.Store
}

func (rejectingCompletionTransactions) DeliverCompletion(
	context.Context,
	subagent.Link,
	string,
) (bool, error) {
	return false, sessionstore.ErrSessionNotAcceptingInput
}
