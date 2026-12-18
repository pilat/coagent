package processsupervisor

import (
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/sessionwire"
)

type (
	testFence       func(context.Context, int64) (func(), error)
	testProcessSpec struct {
		Command    string
		SessionID  int64
		ToolCallID string
		Deadline   time.Duration
		Advertise  bool
	}
)

type testService struct {
	*Supervisor
	store  Store
	ledger *testLedger
}

func newService(store Store, outputRoot string) *testService {
	return &testService{Supervisor: New(outputRoot), store: store, ledger: &testLedger{store: store}}
}

func newTestService(t *testing.T, store Store, reject testFence) *testService {
	t.Helper()
	s := newService(store, t.TempDir())
	s.ledger.reject = reject
	t.Cleanup(func() { _ = s.CancelAll(context.Background()) })
	return s
}

func (s *testService) Start(
	ctx context.Context,
	spec testProcessSpec,
	spawn func(context.Context) (*exec.Cmd, error),
) (sessionwire.Process, error) {
	process, err := s.Session(s.ledger, 1, spec.SessionID).Start(ctx, Spec{
		Command: spec.Command, ToolCallID: spec.ToolCallID, Deadline: spec.Deadline, Advertise: spec.Advertise,
	}, spawn)
	if err != nil {
		return sessionwire.Process{}, err
	}
	return process.Record(), nil
}

func (s *testService) Advertise(ctx context.Context, id string) (bool, error) {
	s.mu.Lock()
	process := s.tracked[id]
	s.mu.Unlock()
	if process == nil {
		return false, nil
	}
	return s.Session(s.ledger, 1, process.record.SessionID).Advertise(ctx, process)
}

func (s *testService) CancelProcess(
	ctx context.Context,
	owner int64,
	id string,
	intent sessionwire.ProcessIntent,
) (bool, error) {
	return s.Session(s.ledger, 1, owner).Cancel(ctx, id, intent)
}

func (s *testService) CancelSessions(ctx context.Context, ids []int64, intent sessionwire.ProcessIntent) (int, error) {
	return cancelTree(ctx, s.Supervisor, s.store, ids, intent)
}

func (s *testService) CancelTree(ctx context.Context, ids []int64, intent sessionwire.ProcessIntent) (int, error) {
	return cancelTree(ctx, s.Supervisor, s.store, ids, intent)
}

func (s *testService) InterruptNonterminal(ctx context.Context) (int, error) {
	rows, err := s.store.ListRunning(ctx)
	if err != nil {
		return 0, err
	}
	previews, err := s.RecoverProcesses(ctx, rows)
	if err != nil {
		return 0, err
	}
	return backgroundprocess.NewService(s.store).InterruptNonterminal(ctx, rows, previews)
}

func (s *testService) Running(ctx context.Context, id int64) ([]sessionwire.Process, error) {
	return s.Session(s.ledger, 1, id).Running(ctx)
}

func (s *testService) admissionClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func cancelTree(
	ctx context.Context,
	s *Supervisor,
	store Store,
	ids []int64,
	intent sessionwire.ProcessIntent,
) (int, error) {
	ledger := backgroundprocess.NewService(store)
	count, recordErr := ledger.RecordCancel(ctx, ids, intent)
	joinErr := s.CancelSessions(ctx, ids, intent)
	if joinErr != nil {
		return count, errors.Join(recordErr, joinErr)
	}
	return count, errors.Join(recordErr, ledger.SettleCancelled(ctx, ids, intent))
}

func testSpec(sessionID int64) testProcessSpec {
	return testProcessSpec{
		SessionID:  sessionID,
		ToolCallID: "call_1",
		Deadline:   30 * time.Second,
		Advertise:  true,
	}
}

func startTestProcess(t *testing.T, service *testService, spec testProcessSpec, command string) sessionwire.Process {
	t.Helper()

	record, err := service.Start(context.Background(), spec, func(ctx context.Context) (*exec.Cmd, error) {
		return exec.CommandContext(ctx, "sh", "-c", command), nil
	})
	require.NoError(t, err)

	return record
}
