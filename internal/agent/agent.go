package agent

import (
	"context"
	"sync"

	"go.uber.org/zap"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool/builtin"
)

// Server supplies one tree's protocol capabilities and control stream.
type Server interface {
	sessionbuild.Agent
	Follow(ctx context.Context, consume func(message *agentv1.AttachResponse)) error
	Answer(ctx context.Context, requestID uint64, err error) error
	OpenSession(ctx context.Context, sessionID int64) (sessionwire.Opening, error)
	ReportRunStart(ctx context.Context, sessionID int64) error
	ReportRunEnd(ctx context.Context, sessionID int64, report sessionwire.RunEnd) error
}

// Agent owns the live sessions and tool resources of one session tree.
type Agent struct {
	server    Server
	build     sessionbuild.BuildInput
	resources *builtin.Resources
	mu        sync.Mutex
	runs      map[int64]*run
	retiring  map[int64]<-chan struct{}
	work      sync.WaitGroup
}

type run struct {
	cancel     context.CancelFunc
	session    *session.Session
	agentType  string
	choice     *agentv1.SetModel
	retirement <-chan struct{}
}

// New keeps resources across runs until the tree's agent ends.
func New(server Server, build sessionbuild.BuildInput) *Agent {
	return &Agent{
		server:    server,
		build:     build,
		resources: builtin.NewResources(),
		runs:      make(map[int64]*run),
		retiring:  make(map[int64]<-chan struct{}),
	}
}

// Run follows control until cancellation, then joins runs before closing their resources.
func (a *Agent) Run(ctx context.Context) {
	defer a.close(ctx)

	err := a.server.Follow(ctx, func(message *agentv1.AttachResponse) { a.control(ctx, message) })
	if err != nil && ctx.Err() == nil {
		logger.Ctx(ctx).Named("agent.control").Error("control_stream_ended", zap.Error(err))
	}
}

func (a *Agent) control(ctx context.Context, message *agentv1.AttachResponse) {
	switch payload := message.GetMessage().(type) {
	case *agentv1.AttachResponse_Activate:
		a.activate(ctx, payload.Activate)
	case *agentv1.AttachResponse_Stop:
		a.mu.Lock()

		if r := a.runs[payload.Stop.GetSessionId()]; r != nil {
			r.cancel()
		}

		a.mu.Unlock()
	case *agentv1.AttachResponse_SetModel:
		a.setModel(payload.SetModel)
		a.answer(ctx, message.GetRequestId(), nil)
	case *agentv1.AttachResponse_RetireSession:
		a.retireSession(ctx, message.GetRequestId(), payload.RetireSession.GetSessionId())
	}
}

func (a *Agent) activate(ctx context.Context, activation *agentv1.Activate) {
	ctx, cancel := context.WithCancel(ctx)
	r := &run{cancel: cancel}

	a.mu.Lock()
	r.retirement = a.retiring[activation.GetSessionId()]
	a.runs[activation.GetSessionId()] = r
	a.mu.Unlock()
	a.work.Add(1)

	go a.run(ctx, activation, r)
}

func (a *Agent) setModel(choice *agentv1.SetModel) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if r := a.runs[choice.GetSessionId()]; r != nil {
		r.choice = choice
		if r.session != nil {
			r.session.SwitchModel(
				sessionbuild.ModelFacts(a.build.Config, r.agentType, choice.GetModel(), choice.GetEffort()),
			)
		}
	}
}

func (a *Agent) answer(ctx context.Context, requestID uint64, err error) {
	if answerErr := a.server.Answer(ctx, requestID, err); answerErr != nil {
		logger.Ctx(ctx).Named("agent.control").Warn("answer_control", zap.Error(answerErr))
	}
}

func (a *Agent) close(ctx context.Context) {
	log := logger.Ctx(ctx).Named("agent.control")
	if value := recover(); value != nil {
		log.Error("agent_panic", zap.Any("panic", value), zap.Stack("stack"))
	}

	a.mu.Lock()

	for _, r := range a.runs {
		r.cancel()
	}

	a.mu.Unlock()
	a.work.Wait()

	if err := a.resources.Close(); err != nil {
		log.Warn("close_tool_resources", zap.Error(err))
	}
}
