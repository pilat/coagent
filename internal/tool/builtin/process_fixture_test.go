package builtin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ processsupervisor.Ledger = testProcessLedger{}

type testProcessLedger struct {
	backgroundprocess.Store
	sessions *sessionstore.Store
}

type testProcessService struct {
	*processsupervisor.Processes
	supervisor *processsupervisor.Supervisor
	ledger     testProcessLedger
}

func (l testProcessLedger) RegisterProcess(ctx context.Context, sessionID int64, record sessionwire.Process) error {
	owner, err := l.sessions.GetSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("load process owner: %w", err)
	}
	root := owner.RootID
	if root == 0 {
		root = owner.ID
	}
	record.SessionID, record.RootSessionID = sessionID, root
	return l.InsertProcess(ctx, record)
}

func (l testProcessLedger) UpdateProcessOutput(ctx context.Context, _ int64, id string, size int64) error {
	return l.UpdateOutputSize(ctx, id, size)
}

func (l testProcessLedger) AdvertiseProcess(ctx context.Context, _ int64, id string) (bool, error) {
	return l.Advertise(ctx, id, time.Now())
}

func (l testProcessLedger) FinalizeProcess(
	ctx context.Context,
	_ int64,
	id string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, error) {
	record, _, err := l.Finalize(ctx, id, end)
	return record, err
}

func (l testProcessLedger) ListRunningProcesses(ctx context.Context, sessionID int64) ([]sessionwire.Process, error) {
	records, err := l.ListRunningBySessions(ctx, []int64{sessionID})
	return slices.DeleteFunc(records, func(p sessionwire.Process) bool { return p.AdvertisedAt == nil }), err
}

func (l testProcessLedger) GetProcess(ctx context.Context, sessionID int64, id string) (sessionwire.Process, error) {
	record, err := l.Store.GetProcess(ctx, id)
	if err == nil && record.SessionID != sessionID {
		return sessionwire.Process{}, sessionwire.ErrProcessNotFound
	}
	return record, err
}

func (s *testProcessService) Store() backgroundprocess.Store { return s.ledger.Store }

func (s *testProcessService) forSession(sessionID int64) *processsupervisor.Processes {
	return s.supervisor.Session(s.ledger, 1, sessionID)
}

func quoteShell(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
