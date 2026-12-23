package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"go.uber.org/zap"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agentclient"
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
	Answer(ctx context.Context, request *agentv1.AnswerRequest) error
	OpenSession(ctx context.Context, sessionID int64) (sessionwire.Opening, error)
	LoadSources(ctx context.Context, sessionID int64) (sessionwire.Sources, error)
	ReportRunStart(ctx context.Context, sessionID int64) error
	ReportRunEnd(ctx context.Context, sessionID int64, report sessionwire.RunEnd) error
}

// Agent owns the runs, background processes and tool resources of one session tree.
type Agent struct {
	server    Server
	build     sessionbuild.BuildInput
	tree      sessionwire.Tree
	resources *builtin.Resources
	mu        sync.Mutex
	runs      map[int64]*run
	retiring  map[int64]<-chan struct{}
	work      sync.WaitGroup
	cancel    context.CancelFunc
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

// Run joins owned resources and reports unexpected control loss; cancellation is orderly.
func (a *Agent) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)

	a.cancel = cancel
	defer a.close(ctx)
	defer cancel()

	err := a.server.Follow(ctx, func(message *agentv1.AttachResponse) { a.control(ctx, message) })
	if ctx.Err() != nil {
		return nil
	}

	if err == nil {
		err = io.ErrUnexpectedEOF
	}

	return fmt.Errorf("follow agent control stream: %w", err)
}

func (a *Agent) control(ctx context.Context, message *agentv1.AttachResponse) {
	switch payload := message.GetMessage().(type) {
	case *agentv1.AttachResponse_Tree:
		var tree sessionwire.Tree
		if err := json.Unmarshal(payload.Tree, &tree); err != nil {
			logger.Ctx(ctx).Named("agent.control").Error("decode_tree", zap.Error(err))
			return
		}

		a.tree = tree
	case *agentv1.AttachResponse_Activate:
		a.activate(ctx, payload.Activate)
	case *agentv1.AttachResponse_Stop:
		a.mu.Lock()

		if r := a.runs[payload.Stop.GetSessionId()]; r != nil {
			r.cancel()
		}

		a.mu.Unlock()
	case *agentv1.AttachResponse_Shutdown:
		a.cancel()
	case *agentv1.AttachResponse_SetModel:
		a.setModel(payload.SetModel)
		a.answer(ctx, &agentv1.AnswerRequest{RequestId: message.GetRequestId()}, nil)
	case *agentv1.AttachResponse_RetireSession:
		a.retireSession(ctx, message.GetRequestId(), payload.RetireSession.GetSessionId())
	case *agentv1.AttachResponse_CancelProcesses:
		a.work.Go(func() {
			err := a.build.Supervisor.CancelSessions(ctx, payload.CancelProcesses.GetSessionIds(),
				sessionwire.ProcessIntent(payload.CancelProcesses.GetHostIntent()))
			a.answer(ctx, &agentv1.AnswerRequest{RequestId: message.GetRequestId()}, err)
		})
	case *agentv1.AttachResponse_RecoverProcesses:
		a.work.Go(func() {
			previews, err := a.build.Supervisor.RecoverProcesses(ctx,
				agentclient.ProcessRecords(payload.RecoverProcesses.GetProcesses()))
			a.answer(ctx, &agentv1.AnswerRequest{
				RequestId: message.GetRequestId(),
				Previews:  processPreviewMessages(previews),
			}, err)
		})
	case *agentv1.AttachResponse_ReadFile, *agentv1.AttachResponse_PutFile,
		*agentv1.AttachResponse_InspectFiles, *agentv1.AttachResponse_GetBranch, *agentv1.AttachResponse_ListSkills:
		a.read(ctx, message)
	}
}

func processPreviewMessages(previews map[string]sessionwire.OutputPreview) []*agentv1.ProcessPreview {
	messages := make([]*agentv1.ProcessPreview, 0, len(previews))
	for id, preview := range previews {
		messages = append(messages, &agentv1.ProcessPreview{
			ProcessId: id,
			Text:      preview.Text,
			Status:    preview.Status,
		})
	}

	return messages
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
				sessionbuild.ModelFacts(a.tree.Models, r.agentType, choice.GetModel(), choice.GetEffort()),
			)
		}
	}
}

func (a *Agent) answer(ctx context.Context, request *agentv1.AnswerRequest, err error) {
	if err != nil {
		request.Error = err.Error()
	}

	if answerErr := a.server.Answer(ctx, request); answerErr != nil {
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

	if err := a.build.Supervisor.CancelAll(context.WithoutCancel(ctx)); err != nil {
		log.Warn("cancel_processes", zap.Error(err))
	}

	if err := a.resources.Close(); err != nil {
		log.Warn("close_tool_resources", zap.Error(err))
	}
}
