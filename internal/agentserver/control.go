package agentserver

import (
	"context"
	"errors"
	"sync"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/version"
)

type control struct {
	mu       sync.Mutex
	sequence uint64
	queue    []*agentv1.AttachResponse
	requests map[uint64]*answer
	wake     chan struct{}
	attached bool
	ended    bool
}

type answer struct {
	done     chan error
	previews map[string]sessionwire.OutputPreview
}

// Attach accepts one agent of this build and streams its queued control messages.
func (s *Server) Attach(ctx context.Context, request *agentv1.AttachRequest,
	stream agentv1connect.AgentServiceAttachServerStream,
) error {
	if request.GetBuildVersion() != version.Version {
		return connect.Errorf(connect.CodeFailedPrecondition, "agent build %q differs from server build %q",
			request.GetBuildVersion(), version.Version)
	}

	commands, _ := ctx.Value(controlKey{}).(*control)
	if err := commands.attach(); err != nil {
		return err
	}

	for {
		message, err := commands.next(ctx)
		if err != nil {
			return callError(err)
		}

		if err := stream.Send(message); err != nil {
			return callError(err)
		}
	}
}

// Answer resolves only a still-open request made to this token's own agent.
func (*Server) Answer(ctx context.Context, request *agentv1.AnswerRequest) (*agentv1.AnswerResponse, error) {
	commands, _ := ctx.Value(controlKey{}).(*control)
	if !commands.answer(request) {
		return nil, connect.Errorf(
			connect.CodePermissionDenied,
			"request %d is not open for this agent",
			request.GetRequestId(),
		)
	}

	return &agentv1.AnswerResponse{}, nil
}

// RetireSession queues resource retirement; callers join its answer outside the tree fence.
func (s *Server) RetireSession(rootID, sessionID int64) <-chan error {
	commands := s.treeControl(rootID)
	if commands == nil {
		return nil
	}

	return commands.request(&agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_RetireSession{RetireSession: &agentv1.RetireSession{SessionId: sessionID}},
	})
}

func newControl() *control {
	return &control{
		requests: make(map[uint64]*answer),
		wake:     make(chan struct{}, 1),
	}
}

func (s *Server) treeControl(rootID int64) *control {
	s.mu.Lock()
	defer s.mu.Unlock()

	for hash, root := range s.tokens {
		if root == rootID {
			return s.controls[hash]
		}
	}

	return nil
}

func (c *control) attach() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.attached {
		return connect.Errorf(connect.CodeAlreadyExists, "this agent token is already attached")
	}

	c.attached = true

	return nil
}

func (c *control) send(message *agentv1.AttachResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.ended {
		c.enqueue(message)
	}
}

func (c *control) request(message *agentv1.AttachResponse) <-chan error {
	return c.requestAnswer(message).done
}

func (c *control) requestAnswer(message *agentv1.AttachResponse) *answer {
	c.mu.Lock()
	defer c.mu.Unlock()

	pending := &answer{done: make(chan error, 1)}
	if c.ended {
		pending.done <- errAgentEnded

		return pending
	}

	message.RequestId = c.sequence + 1
	c.requests[message.RequestId] = pending
	c.enqueue(message)

	return pending
}

func (c *control) forget(requestID uint64) {
	c.mu.Lock()
	delete(c.requests, requestID)
	c.mu.Unlock()
}

func (c *control) enqueue(message *agentv1.AttachResponse) {
	c.sequence++
	message.Sequence = c.sequence
	c.queue = append(c.queue, message)

	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *control) next(ctx context.Context) (*agentv1.AttachResponse, error) {
	for {
		c.mu.Lock()
		if len(c.queue) != 0 {
			message := c.queue[0]
			c.queue[0] = nil
			c.queue = c.queue[1:]
			c.mu.Unlock()

			return message, nil
		}

		ended := c.ended
		c.mu.Unlock()

		if ended {
			return nil, errAgentEnded
		}

		select {
		case <-c.wake:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (c *control) answer(request *agentv1.AnswerRequest) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	requestID := request.GetRequestId()

	pending := c.requests[requestID]
	if pending == nil {
		return false
	}

	delete(c.requests, requestID)
	var err error

	if message := request.GetError(); message != "" {
		err = errors.New(message)
	}

	pending.previews = make(map[string]sessionwire.OutputPreview, len(request.GetPreviews()))
	for _, preview := range request.GetPreviews() {
		pending.previews[preview.GetProcessId()] = sessionwire.OutputPreview{
			Text:   preview.GetText(),
			Status: preview.GetStatus(),
		}
	}

	pending.done <- err

	return true
}

func (c *control) end() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.ended = true

	for id, pending := range c.requests {
		pending.done <- errAgentEnded

		delete(c.requests, id)
	}

	select {
	case c.wake <- struct{}{}:
	default:
	}
}
