package daemon

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

type followUpCancellationRead struct{}

type followUpCancellationAgent struct {
	agent.Server
	child    *atomic.Int64
	failed   *atomic.Bool
	requests sync.Map
	first    sync.Once
	retiring chan struct{}
	release  chan struct{}
	returned chan error
}

type followUpFailureModel struct {
	session.Model
	failed *atomic.Bool
}

type followUpCancellationLinks struct {
	subagent.Store
	child   *atomic.Int64
	tool    atomic.Int32
	async   atomic.Int32
	entered chan struct{}
	waking  chan struct{}
}

func (a *followUpCancellationAgent) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	return a.Server.Follow(ctx, func(message *agentv1.AttachResponse) {
		if retire := message.GetRetireSession(); retire != nil && retire.GetSessionId() == a.child.Load() {
			a.requests.Store(message.GetRequestId(), true)
		}
		consume(message)
	})
}

func (a *followUpCancellationAgent) Answer(ctx context.Context, requestID uint64,
	previews map[string]sessionwire.OutputPreview, err error,
) error {
	if _, retirement := a.requests.LoadAndDelete(requestID); retirement {
		a.first.Do(func() { close(a.retiring) })
		<-a.release
	}
	return a.Server.Answer(ctx, requestID, previews, err)
}

func (a *followUpCancellationAgent) SendToChild(ctx context.Context, callerID, childID int64,
	callID, message string,
) (int64, error) {
	ctx = context.WithValue(ctx, followUpCancellationRead{}, "tool")
	parentID, err := a.Server.SendToChild(ctx, callerID, childID, callID, message)
	if message == "CANCELLED_CHILD_FOLLOW_UP" {
		a.returned <- err
	}
	return parentID, err
}

func (a *followUpCancellationAgent) Model(id int64) session.Model {
	model := a.Server.Model(id)
	if id == a.child.Load() {
		return followUpFailureModel{
			Model:  model,
			failed: a.failed,
		}
	}
	return model
}

func (m followUpFailureModel) Chat(ctx context.Context, request llmwire.Request) (*llmwire.Response, error) {
	if m.failed.Swap(false) {
		return nil, errors.New("fixture child failed before follow-up")
	}
	return m.Model.Chat(ctx, request)
}

func (s *followUpCancellationLinks) GetLink(ctx context.Context, id int64) (*subagent.Link, error) {
	link, err := s.Store.GetLink(ctx, id)
	if id != s.child.Load() {
		return link, err
	}
	switch ctx.Value(followUpCancellationRead{}) {
	case "tool":
		if s.tool.Add(1) == 3 {
			close(s.entered)
		}
	case "async":
		if s.async.Add(1) == 2 {
			close(s.waking)
		}
	}
	return link, err
}
