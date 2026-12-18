package processsupervisor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Spec sets the command's total lifetime and whether it is advertised before Bash returns.
type Spec struct {
	Command    string
	ToolCallID string
	Deadline   time.Duration
	Advertise  bool
}

// Processes restricts launch and cancellation to one session and its original ledger client.
type Processes struct {
	supervisor *Supervisor
	ledger     Ledger
	projectID  int64
	sessionID  int64
}

// Start refuses an already-cancelled call; after launch, registration and supervision outlive ctx.
// A registration failure kills and joins the group before returning.
func (s *Processes) Start(
	ctx context.Context,
	spec Spec,
	spawn func(context.Context) (*exec.Cmd, error),
) (*Process, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("start process: %w", err)
	}

	if s.supervisor.outputRoot == "" {
		return nil, errors.New("process output directory is unavailable")
	}

	class, err := s.supervisor.reserve(s.sessionID, spec)
	if err != nil {
		return nil, err
	}

	launched, err := s.launch(ctx, spec, spawn)
	if err != nil {
		s.supervisor.releaseReservation(s.sessionID, class)

		return nil, err
	}

	launched.class = class
	s.supervisor.track(launched)

	if err := s.ledger.RegisterProcess(context.WithoutCancel(ctx), s.sessionID, launched.record); err != nil {
		return nil, s.abortUnpersisted(launched, err)
	}

	s.supervisor.mu.Lock()
	closed := s.supervisor.closed || s.supervisor.killed[s.sessionID]
	s.supervisor.mu.Unlock()
	s.startSupervisor(context.WithoutCancel(ctx), launched)

	if closed {
		return nil, ErrClosed
	}

	return launched, nil
}

// Advertise trades a live candidate slot for an advertised slot; an ended process returns false.
func (s *Processes) Advertise(ctx context.Context, process *Process) (bool, error) {
	supervisor := s.supervisor
	supervisor.mu.Lock()
	defer supervisor.mu.Unlock()

	if supervisor.tracked[process.record.ID] == nil {
		return false, nil
	}

	if process.class == admissionCandidate && supervisor.background[s.sessionID] >= BackgroundProcessLimit {
		return false, ErrSlotLimit
	}

	advertised, err := s.ledger.AdvertiseProcess(ctx, s.sessionID, process.record.ID)
	if err != nil {
		return false, fmt.Errorf("advertise process: %w", err)
	}

	if advertised && process.class == admissionCandidate {
		supervisor.candidates[s.sessionID]--
		supervisor.background[s.sessionID]++
		process.class = admissionBackground
	}

	return advertised, nil
}

// Find uses live launch facts when available, otherwise reads the ledger for this session.
func (s *Processes) Find(ctx context.Context, processID string) (sessionwire.Process, error) {
	s.supervisor.mu.Lock()
	process := s.supervisor.tracked[processID]
	s.supervisor.mu.Unlock()

	if process != nil && process.record.SessionID == s.sessionID {
		return process.Record(), nil
	}

	record, err := s.ledger.GetProcess(ctx, s.sessionID, processID)
	if err != nil {
		// Tool errors keep their text because the loop detector compares it.
		return record, fmt.Errorf("%w", err)
	}

	return record, nil
}

// Cancel joins a live group on success; ctx only bounds the wait, and the first terminal cause wins.
// Its boolean reports whether the requested cause won in the ledger.
func (s *Processes) Cancel(ctx context.Context, processID string, intent sessionwire.ProcessIntent) (bool, error) {
	s.supervisor.mu.Lock()
	process := s.supervisor.tracked[processID]
	s.supervisor.mu.Unlock()

	if process != nil && process.record.SessionID == s.sessionID {
		process.stop(intent)

		if err := joinProcess(ctx, process); err != nil {
			return false, err
		}

		return process.result.HostIntent == intent, process.err
	}

	record, err := s.ledger.GetProcess(ctx, s.sessionID, processID)
	if err != nil {
		return false, fmt.Errorf("load process for cancellation: %w", err)
	}

	if record.State.Terminal() {
		return false, nil
	}

	final, err := finalizeWithRetry(ctx, s.ledger, s.sessionID, processID, sessionwire.ProcessEnd{
		State: sessionwire.IntentToState(intent), HostIntent: intent, OutputSize: record.OutputSize,
		Preview: OutputPreview(record.OutputPath),
	})

	return err == nil && final.HostIntent == intent, err
}

// Running includes only advertised rows, oldest first; commands come from live memory and vanish on restart.
func (s *Processes) Running(ctx context.Context) ([]sessionwire.Process, error) {
	processes, err := s.ledger.ListRunningProcesses(ctx, s.sessionID)
	if err != nil {
		return nil, fmt.Errorf("list running processes: %w", err)
	}

	s.supervisor.mu.Lock()

	for i := range processes {
		if live := s.supervisor.tracked[processes[i].ID]; live != nil {
			processes[i].Command = live.record.Command
		}
	}

	s.supervisor.mu.Unlock()
	slices.SortFunc(processes, func(a, b sessionwire.Process) int { return cmp.Compare(a.ID, b.ID) })

	return processes, nil
}

// RemoveOutput deletes only unadvertised candidate files; the caller must first join their owner.
func (s *Processes) RemoveOutput(process *Process) error {
	if process.record.AdvertisedAt != nil || process.class == admissionBackground {
		return nil
	}

	return removeOutput(process.record.OutputPath)
}

func (s *Processes) abortUnpersisted(launched *Process, insertErr error) error {
	_ = killProcessGroup(launched.processGroup)
	_ = launched.cmd.Wait()
	s.supervisor.joinGuardian(launched)
	_ = launched.collector.Close()
	removeErr := removeOutput(launched.record.OutputPath)
	s.supervisor.releaseTracked(launched)

	return errors.Join(fmt.Errorf("persist background process: %w", insertErr), removeErr)
}

func (s *Processes) startSupervisor(ctx context.Context, launched *Process) {
	go func() {
		defer s.supervisor.releaseTracked(launched)
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Ctx(ctx).Named("processsupervisor.supervise").Error(
					"panic", zap.Any("recovered", recovered), zap.Stack("stack"),
				)
			}
		}()

		s.supervisor.supervise(ctx, launched)
	}()
}

func removeOutput(path string) error {
	for _, name := range []string{path, path + ".guard"} {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove candidate output file: %w", err)
		}
	}

	return nil
}
