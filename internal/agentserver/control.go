package agentserver

import (
	"context"
	"errors"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"go.uber.org/zap"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/version"
)

type control struct {
	mu            sync.Mutex
	calls         sync.WaitGroup
	sequence      uint64
	queue         []*agentv1.AttachResponse
	requests      map[uint64]*answer
	abandoned     map[uint64]struct{} // Answers the agent still owes to callers that gave up.
	wake          chan struct{}
	createdAt     time.Time
	attached      bool
	attachedAt    time.Time
	ended         bool
	err           error
	launched      bool // Until then nobody hears a stop, so it ends the preparation.
	overdue       chan error
	missed        bool
	attachTimer   *time.Timer
	shutdownTimer *time.Timer
	virtualKeys   map[string]string
}

type answer struct {
	done         chan error
	response     *agentv1.AnswerRequest
	timer        *time.Timer
	settledOnEnd bool
}

// Attach accepts one agent of this build and streams its queued control messages.
func (s *Server) Attach(ctx context.Context, request *agentv1.AttachRequest,
	stream agentv1connect.AgentServiceAttachServerStream,
) error {
	if request.GetBuildVersion() != version.Version {
		return connect.Errorf(connect.CodeFailedPrecondition, "agent build %q differs from server build %q",
			request.GetBuildVersion(), version.Version)
	}

	root, ok := ctx.Value(rootKey{}).(int64)
	if !ok {
		return connect.Errorf(connect.CodeUnauthenticated, "the agent's root identity is missing")
	}

	commands, _ := ctx.Value(controlKey{}).(*control)
	if err := commands.attach(); err != nil {
		return err
	}

	logger.Ctx(ctx).Named("agentserver.control").Debug("agent_attached",
		zap.Int64("root_id", root))

	defer commands.miss(errDetached)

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

// Answer resolves an open request of this token's own agent and drops the answer its caller gave up on.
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

	return commands.requestWithin(stopTimeout, ErrStopOverdue, &agentv1.AttachResponse{
		Message: &agentv1.AttachResponse_RetireSession{RetireSession: &agentv1.RetireSession{SessionId: sessionID}},
	})
}

func newControl() *control {
	return &control{
		createdAt: time.Now(),
		requests:  make(map[uint64]*answer),
		abandoned: make(map[uint64]struct{}),
		wake:      make(chan struct{}, 1),
		overdue:   make(chan error, 1),
	}
}

func (s *Server) treeControl(rootID int64) *control {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.current[rootID]
}

func (c *control) attach() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.attached {
		return connect.Errorf(connect.CodeAlreadyExists, "this agent token is already attached")
	}

	if c.ended {
		return c.err
	}

	c.attached = true

	c.attachedAt = time.Now()
	if c.attachTimer != nil {
		c.attachTimer.Stop()
	}

	return nil
}

func (c *control) send(message *agentv1.AttachResponse) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.ended {
		return c.err
	}

	c.enqueue(message)

	return nil
}

func (c *control) requestAnswer(message *agentv1.AttachResponse) *answer {
	c.mu.Lock()
	defer c.mu.Unlock()

	pending := &answer{done: make(chan error, 1)}
	pending.settledOnEnd = message.GetCancelProcesses() != nil ||
		message.GetRetireSession() != nil || message.GetSetModel() != nil

	// An agent that was not launched has no process to end and no session to retire.
	nothingToEnd := c.unreachable() && (message.GetCancelProcesses() != nil || message.GetRetireSession() != nil)

	if c.ended || nothingToEnd {
		err := c.err
		if pending.settledOnEnd {
			err = nil
		}

		pending.done <- err

		return pending
	}

	message.RequestId = c.sequence + 1
	c.requests[message.RequestId] = pending
	c.enqueue(message)

	return pending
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
		err := c.err
		c.mu.Unlock()

		if ended {
			return nil, err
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
		_, abandoned := c.abandoned[requestID]
		delete(c.abandoned, requestID)

		return abandoned
	}

	delete(c.requests, requestID)

	if pending.timer != nil {
		pending.timer.Stop()
	}
	var err error

	if message := request.GetError(); message != "" {
		err = errors.New(message)
	}

	pending.response = request
	pending.done <- err

	return true
}

func (c *control) end(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.ended = true
	c.err = err

	c.queue = nil
	if c.attachTimer != nil {
		c.attachTimer.Stop()
	}

	if c.shutdownTimer != nil {
		c.shutdownTimer.Stop()
	}

	for id, pending := range c.requests {
		if pending.timer != nil {
			pending.timer.Stop()
		}

		answerErr := err
		if pending.settledOnEnd {
			answerErr = nil
		}

		pending.done <- answerErr

		delete(c.requests, id)
	}

	clear(c.abandoned)

	select {
	case c.wake <- struct{}{}:
	default:
	}
}
