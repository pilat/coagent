package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

var _ Server = (*scriptedServer)(nil)

type reportedRun struct {
	id     int64
	report sessionwire.RunEnd
}

type scriptedServer struct {
	sessionbuild.Agent
	controls  chan *agentv1.AttachResponse
	answers   chan uint64
	ends      chan reportedRun
	opening   sessionwire.Opening
	onOpen    func(context.Context, int64) (sessionwire.Opening, error)
	onSources func(context.Context, int64) (sessionwire.Sources, error)
	onChat    func(context.Context, llmwire.Request) (*llmwire.Response, error)
	onCommit  func(context.Context, sessionwire.Commit) (*sessionwire.CommitResult, error)
}

type scriptedModel struct{ server *scriptedServer }

func newScriptedServer(t *testing.T) (*scriptedServer, sessionbuild.BuildInput) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	s := &scriptedServer{
		controls: make(chan *agentv1.AttachResponse, 8),
		answers:  make(chan uint64, 8),
		ends:     make(chan reportedRun, 8),
		opening: sessionwire.Opening{
			Record: &sessionwire.SessionRecord{ID: 1, AgentType: "explore"},
			Model:  "initial",
		},
	}
	s.controls <- treeMessage(t, sessionwire.Tree{
		WorkDir: t.TempDir(),
		Sandbox: &sessionwire.Sandbox{},
	})
	return s, sessionbuild.BuildInput{
		Supervisor: processsupervisor.New(t.TempDir()),
	}
}

func treeMessage(t *testing.T, tree sessionwire.Tree) *agentv1.AttachResponse {
	t.Helper()
	data, err := json.Marshal(tree)
	require.NoError(t, err)
	return &agentv1.AttachResponse{Message: &agentv1.AttachResponse_Tree{Tree: data}}
}

func startAgent(t *testing.T, a *Agent) (context.CancelFunc, <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		assert.NoError(t, a.Run(ctx))
	}()
	t.Cleanup(cancel)
	return cancel, done
}

func activateMessage(id int64) *agentv1.AttachResponse {
	return &agentv1.AttachResponse{Message: &agentv1.AttachResponse_Activate{Activate: &agentv1.Activate{
		SessionId:    id,
		InputPending: true,
	}}}
}

func stopMessage(id int64) *agentv1.AttachResponse {
	return &agentv1.AttachResponse{Message: &agentv1.AttachResponse_Stop{Stop: &agentv1.Stop{SessionId: id}}}
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for agent protocol event")
		var zero T
		return zero
	}
}

func (s *scriptedServer) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case message := <-s.controls:
			consume(message)
		}
	}
}

func (s *scriptedServer) Answer(
	_ context.Context,
	request *agentv1.AnswerRequest,
) error {
	s.answers <- request.GetRequestId()
	return nil
}

func (s *scriptedServer) OpenSession(ctx context.Context, id int64) (sessionwire.Opening, error) {
	if s.onOpen != nil {
		return s.onOpen(ctx, id)
	}
	opening := s.opening
	record := *opening.Record
	record.ID = id
	opening.Record = &record
	return opening, nil
}

func (s *scriptedServer) LoadSources(ctx context.Context, id int64) (sessionwire.Sources, error) {
	if s.onSources != nil {
		return s.onSources(ctx, id)
	}

	return sessionwire.Sources{}, nil
}

func (*scriptedServer) ReportRunStart(context.Context, int64) error { return nil }

func (s *scriptedServer) ReportRunEnd(_ context.Context, id int64, report sessionwire.RunEnd) error {
	s.ends <- reportedRun{id: id, report: report}
	return nil
}

func (*scriptedServer) Events(int64) session.Events { return nil }

func (s *scriptedServer) Model(int64) session.Model { return scriptedModel{server: s} }

func (m scriptedModel) Chat(ctx context.Context, request llmwire.Request) (*llmwire.Response, error) {
	if m.server.onChat != nil {
		return m.server.onChat(ctx, request)
	}
	return nil, errors.New("fixture model refused")
}

func (s *scriptedServer) Commit(ctx context.Context, commit sessionwire.Commit) (*sessionwire.CommitResult, error) {
	if s.onCommit != nil {
		return s.onCommit(ctx, commit)
	}
	return &sessionwire.CommitResult{}, nil
}

func (*scriptedServer) LoadActiveMessages(context.Context, int64) ([]*transcript.Message, error) {
	return []*transcript.Message{{ID: 1, Role: llmwire.RoleUser, Content: "work"}}, nil
}

func (*scriptedServer) ListPending(context.Context, int64) ([]*sessionwire.InboxInput, error) {
	return nil, nil
}

func (*scriptedServer) ListRunningProcesses(context.Context, int64) ([]sessionwire.Process, error) {
	return nil, nil
}

func (*scriptedServer) LoadCompletionCheckState(context.Context, int64) (*sessionwire.CompletionCheckState, error) {
	return &sessionwire.CompletionCheckState{}, nil
}

func (*scriptedServer) HasBackgroundWakeSource(context.Context, int64) (bool, error) {
	return false, nil
}

func (*scriptedServer) HasOutstandingResponseRecovery(context.Context, int64) (bool, error) {
	return false, nil
}

func (*scriptedServer) GetChildSessionStats(context.Context, int64) (int, int, error) {
	return 0, 0, nil
}

func (*scriptedServer) GetSessionTreeUsage(context.Context, int64) (int, int, float64, error) {
	return 0, 0, 0, nil
}
