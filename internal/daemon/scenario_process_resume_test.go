package daemon

import (
	"context"
	"os"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/transcript"
)

type otherTreeReadStore struct {
	Store
	other map[int64]bool
	reads atomic.Int64
}

func TestScenario_ProcessRecoveryResumesOnlyItsOwnTree(t *testing.T) {
	for _, work := range []string{"pending input", "running child", "undelivered child"} {
		t.Run(work, func(t *testing.T) {
			holdOther := make(chan struct{})
			var otherCalls atomic.Int64
			h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
				if hasUserContaining(messages, "other tree") {
					otherCalls.Add(1)
					<-holdOther
					return textReply("other tree answered")
				}
				return textReply("recovered tree started")
			}})
			t.Cleanup(func() { closeOnce(holdOther) })
			otherRoot, recoveringRoot := h.createRoot(nil), h.createRoot(nil)
			process := plantRecoveryProcess(t, h, recoveringRoot, "recovered tree output", false)
			require.NoError(t, os.Mkdir(process.OutputPath+".guard", 0o700))
			require.NoError(t, h.mgr.recoverProcesses(h.ctx))
			_, pending := h.mgr.unrecovered.Load(recoveringRoot)
			require.True(t, pending)
			require.NoError(t, os.Rename(process.OutputPath+".guard", process.OutputPath+".guard.saved"))
			otherSession := prepareTreeResumeWork(t, h, otherRoot, work, "other tree")
			prepareTreeResumeWork(t, h, recoveringRoot, work, "recovering tree")
			observed := &otherTreeReadStore{
				Store: h.mgr.store,
				other: map[int64]bool{otherRoot: true, otherSession: true},
			}
			h.mgr.store = observed
			settled, err := h.mgr.processesSettled(h.ctx, h.session(recoveringRoot))
			require.NoError(t, err)
			require.False(t, settled)
			h.waitAnswer(recoveringRoot, "recovered tree started")
			assert.Zero(t, observed.reads.Load(), "recovery must leave the other tree's sessions alone")
			assert.Zero(t, otherCalls.Load())
			if work == "undelivered child" {
				assert.Zero(t, h.link(otherSession).DeliveredAt)
			} else {
				pending, err := h.store.ListPending(h.ctx, otherSession)
				require.NoError(t, err)
				assert.Len(t, pending, 1)
			}
		})
	}
}

func (s *otherTreeReadStore) GetSession(ctx context.Context, sessionID int64) (*sessionwire.SessionRecord, error) {
	if s.other[sessionID] {
		s.reads.Add(1)
	}
	return s.Store.GetSession(ctx, sessionID)
}

func prepareTreeResumeWork(t *testing.T, h *harness, root int64, work, prompt string) int64 {
	t.Helper()
	if work == "pending input" {
		_, err := h.store.Enqueue(h.ctx, sessionstore.Input{
			SessionID: root, Source: sessionwire.InputSourceUser, Content: prompt,
		})
		require.NoError(t, err)
		return root
	}
	child, err := h.links.Create(h.ctx, subagent.Create{
		ProjectID:    h.projectID,
		ParentID:     root,
		RootID:       root,
		AgentType:    "general",
		Model:        "fake-model",
		TaskCallID:   "resume-child",
		Depth:        1,
		State:        sessionwire.SubagentStateRunning,
		InitialInput: prompt,
	})
	require.NoError(t, err)
	if work == "undelivered child" {
		_, err := h.store.Commit(h.ctx, sessionwire.Commit{
			SessionID: child, Accept: []sessionwire.Accept{{
				InputID:    pendingResumeInput(t, h, child),
				State:      sessionwire.InputStateAccepted,
				Content:    prompt,
				LinkRef:    -1,
				ModelBound: true,
			}},
			Messages: []*transcript.Message{{Role: llmwire.RoleAssistant, Content: prompt}},
		})
		require.NoError(t, err)
		_, err = h.links.Finalize(h.ctx, child, false)
		require.NoError(t, err)
	}
	return child
}

func pendingResumeInput(t *testing.T, h *harness, sessionID int64) int64 {
	t.Helper()
	input, err := h.store.PeekPending(h.ctx, sessionID)
	require.NoError(t, err)
	return input.ID
}
