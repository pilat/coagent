package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
)

// A model that cannot build a client must be reported and leave the existing session resumable.
func TestSetModelUnknownModelNeverReachesTheRecord(t *testing.T) {
	respond := trivialRespond
	h := newHarness(
		t, harnessOptions{
			configure: withKnownModels([]string{"fake-model"}),
			clientFor: knownModelClient([]string{"fake-model"}, respond),
		},
	)

	events := h.collect()
	h.startInboxWake()
	id, err := h.mgr.Send(h.ctx, h.projectID, "first", "fake-model", nil)
	require.NoError(t, err)
	// The no-wake two-phase check finishes one turn as two assistant rows: the
	// hidden candidate plus the confirmation, both "done" from the stub.
	h.waitUntil("first turn answered", func() bool {
		return countAssistantReplies(h.messages(id)) == 2
	})
	h.waitUntil("session idle", func() bool { return !h.mgr.HasActiveLoop(id) })
	err = h.mgr.SetModel(h.ctx, id, "ghost-model", "")
	require.EqualError(t, err, "unknown model: ghost-model", "an unknown model must be rejected, not persisted")
	assert.Contains(t, err.Error(), "ghost-model")
	rec := h.session(id)
	assert.Equal(t, "fake-model", rec.Model, "the record keeps the model the session can actually run")
	require.NoError(t, h.mgr.sendToSession(h.ctx, id, "second"))
	h.waitUntil("second turn settled", func() bool {
		return countAssistantReplies(h.messages(id)) == 4 || hasSessionErrorNotice(events.snapshot())
	})
	assert.False(t, hasSessionErrorNotice(events.snapshot()), "the session must still be resumable")
	assert.Equal(t, 4, countAssistantReplies(h.messages(id)))
}

// A refused replacement must leave a live run's persisted choice intact.
func TestSetModelLiveRefusalDoesNotPersist(t *testing.T) {
	release := make(chan struct{})
	entered := make(chan struct{}, 4)
	respond := func(_ string, msgs []llmwire.Message) *llmwire.Response {
		if hasUserContaining(msgs, "HOLD") {
			entered <- struct{}{}
			<-release
		}
		return textReply("done")
	}
	h := newHarness(
		t, harnessOptions{
			configure: withKnownModels([]string{"fake-model", "other-model"}),
			clientFor: knownModelClient([]string{"fake-model", "other-model"}, respond),
		},
	)
	defer h.shutdown()
	defer close(release)
	h.startInboxWake()
	id, err := h.mgr.Send(h.ctx, h.projectID, "HOLD please", "fake-model", nil)
	require.NoError(t, err)
	waitForScenarioSignal(t, entered, "first model request")
	before := h.session(id)
	h.mgr.config.UnifiedConfig.Models[1].Provider = "missing"
	err = h.mgr.SetModel(h.ctx, id, "other-model", "high")
	require.EqualError(t, err,
		`construct model other-model: build client: model "other-model" references unknown provider "missing"`,
		"a refused switch must surface to the caller")
	rec := h.session(id)
	assert.Equal(t, "fake-model", rec.Model)
	assert.Equal(t, before.ReasoningLevel, rec.ReasoningLevel)
}
