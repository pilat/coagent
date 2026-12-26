package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

var _ agent.Server = (*heldAfterWaitCommit)(nil)

type heldAfterWaitCommit struct {
	agent.Server
	hold    func(sessionwire.Commit) bool
	reached chan struct{}
}

type waitingSubagentFixture struct {
	*harness
	root       int64
	middle     int64
	secondWait bool
	url        string
	leafCalls  chan struct{}
	fetched    chan struct{}
	release    chan struct{}
}

func newWaitingSubagentFixture(t *testing.T, secondWait, slowCall bool) *waitingSubagentFixture {
	t.Helper()
	f := &waitingSubagentFixture{
		secondWait: secondWait,
		leafCalls:  make(chan struct{}, 16),
		fetched:    make(chan struct{}, 1),
		release:    make(chan struct{}),
	}
	if slowCall {
		server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			f.fetched <- struct{}{}
			select {
			case <-f.release:
			case <-r.Context().Done():
			}
		}))
		t.Cleanup(server.Close)
		f.url = server.URL
	}
	f.harness = newHarness(t, harnessOptions{respond: f.respond})
	t.Cleanup(func() { closeOnce(f.release) })
	return f
}

func (f *waitingSubagentFixture) respond(_ string, messages []llmwire.Message) *llmwire.Response {
	switch {
	case hasUserContaining(messages, "LEAF_A"):
		return textReply("first leaf finished")
	case hasUserContaining(messages, "LEAF_B"):
		f.leafCalls <- struct{}{}
		<-f.release
		return textReply("second leaf finished")
	case hasUserContaining(messages, "MIDDLE"):
		return f.middleResponse(messages)
	case hasToolResultFor(messages, tool.IDTask):
		return textReply("root: " + lastToolResultContent(messages, tool.IDTask))
	default:
		return afterWaitTask("middle", "MIDDLE")
	}
}

func (f *waitingSubagentFixture) middleResponse(messages []llmwire.Message) *llmwire.Response {
	if toolResultForCallID(messages, "b") != nil {
		return textReply("middle finished its real work")
	}
	if f.secondWait && toolResultForCallID(messages, "a") == nil {
		return afterWaitTask("a", "LEAF_A")
	}
	response := afterWaitTask("b", "LEAF_B")
	if f.url != "" {
		response.ToolCalls = append(response.ToolCalls, llmwire.ToolCall{
			ID: "fetch", Name: "webfetch", Arguments: []byte(`{"url":` + mustQuoteJSON(f.url) + `}`),
		})
	}
	return response
}

func (f *waitingSubagentFixture) start() {
	f.t.Helper()
	f.root = f.send("delegate the work", nil)
	f.middle = f.waitLink(f.root, "middle").ChildID
	waitForScenarioSignal(f.t, f.leafCalls, "the leaf's held provider request")
}

func (f *waitingSubagentFixture) holdWaitCommit() <-chan struct{} {
	reached := make(chan struct{}, 1)
	f.decorateAgent = func(server agent.Server) agent.Server {
		return &heldAfterWaitCommit{Server: server, reached: reached, hold: func(c sessionwire.Commit) bool {
			if c.State.Status == nil || *c.State.Status != sessionwire.SessionStatusSuspended {
				return false
			}
			record, err := f.store.GetSession(f.ctx, c.SessionID)
			if err != nil || record.ParentID == 0 {
				return false
			}
			link, err := f.links.GetLinkByTaskCallID(f.ctx, c.SessionID, "b")
			return err == nil && link != nil
		}}
	}
	return reached
}

func (f *waitingSubagentFixture) assertRecovery(t *testing.T, h *harness) {
	t.Helper()
	waitForScenarioSignal(t, f.leafCalls, "the leaf's provider request after recovery")
	h.waitUntil("the waiting middle runner has ended", func() bool { return !h.mgr.HasActiveLoop(f.middle) })
	assert.False(t, h.link(f.middle).Terminal(), "a waiting subagent keeps its round open")
	assert.Equal(t, sessionwire.SessionStatusSuspended, h.session(f.middle).Status)
	assertAfterWaitOwnership(t, h, f.root, f.middle, f.root)
	closeOnce(f.release)
	h.waitUntil("the root receives the real subagent answer", func() bool {
		return !h.mgr.HasActiveLoop(f.root) && lastAssistantTextDTO(h.messages(f.root)) != ""
	})
	assert.Contains(t, lastToolResultContent(h.messages(f.root), tool.IDTask), "middle finished its real work")
	assert.NotContains(t, lastToolResultContent(h.messages(f.root), tool.IDTask), "incomplete")
	for _, id := range []int64{f.root, f.middle} {
		require.NoError(t, llmtest.ValidateToolPairing(h.messages(id)))
	}
	assert.Equal(t, 1, h.countOutbox(f.root, func(text string) bool {
		return text == lastAssistantTextDTO(h.messages(f.root))
	}))
	assertAfterWaitOwnership(t, h, f.root, f.middle, f.root)
}

func (a *heldAfterWaitCommit) Commit(ctx context.Context, c sessionwire.Commit) (*sessionwire.CommitResult, error) {
	if a.hold(c) {
		a.reached <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return a.Server.Commit(ctx, c)
}
