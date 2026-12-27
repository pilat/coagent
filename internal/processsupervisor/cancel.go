package processsupervisor

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

// CancelSessions keeps the first cause and joins matching launches and live groups on success; ctx bounds the join.
// A session_killed intent permanently refuses future launches for the named sessions.
func (s *Supervisor) CancelSessions(ctx context.Context, sessionIDs []int64, intent sessionwire.ProcessIntent) error {
	s.mu.Lock()
	if intent == sessionwire.ProcessIntentSessionKilled {
		for _, id := range sessionIDs {
			s.killed[id] = true
		}
	}

	processes := s.cancelMatchingLocked(intent, func(id int64) bool { return slices.Contains(sessionIDs, id) })
	s.mu.Unlock()

	for _, process := range processes {
		process.cancel()
	}

	return s.joinSessions(ctx, func(id int64) bool { return slices.Contains(sessionIDs, id) })
}

// CancelAll permanently closes admission and joins live work, including launches still being registered.
// A successful return permits closing the ledger; ctx bounds the join.
func (s *Supervisor) CancelAll(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	processes := s.cancelMatchingLocked(sessionwire.ProcessIntentDaemonShutdown, func(int64) bool { return true })
	s.mu.Unlock()

	for _, process := range processes {
		process.cancel()
	}

	return s.joinSessions(ctx, func(int64) bool { return true })
}

func (s *Supervisor) cancelMatchingLocked(intent sessionwire.ProcessIntent, matches func(int64) bool) []*Process {
	var processes []*Process

	for _, process := range s.tracked {
		if !matches(process.record.SessionID) {
			continue
		}

		if process.intent == sessionwire.ProcessIntentNone {
			process.intent = intent
		}

		processes = append(processes, process)
	}

	recordInStartOrder(processes)

	return processes
}

// Processes still die together; only their ledger records wait for each other.
func recordInStartOrder(processes []*Process) {
	slices.SortFunc(processes, func(a, b *Process) int {
		return cmp.Compare(a.record.ID, b.record.ID)
	})

	latest := make(map[int64]*Process)

	for _, process := range processes {
		if earlier := latest[process.record.SessionID]; earlier != nil {
			process.recordAfter = earlier.done
		}

		latest[process.record.SessionID] = process
	}
}

func (s *Supervisor) joinSessions(ctx context.Context, matches func(int64) bool) error {
	timer := time.NewTimer(joinGrace)
	defer timer.Stop()

	for {
		s.mu.Lock()
		pending := 0

		for id, count := range s.live {
			if matches(id) {
				pending += count
			}
		}

		changed := s.changed
		s.mu.Unlock()

		if pending == 0 {
			return nil
		}

		select {
		case <-changed:
		case <-ctx.Done():
			return fmt.Errorf("join %d admitted processes: %w", pending, ctx.Err())
		case <-timer.C:
			return fmt.Errorf("join %d admitted processes: %w", pending, context.DeadlineExceeded)
		}
	}
}

func joinProcess(ctx context.Context, process *Process) error {
	timer := time.NewTimer(joinGrace)
	defer timer.Stop()

	select {
	case <-process.done:
		return process.err
	case <-ctx.Done():
		return fmt.Errorf("join process %s: %w", process.record.ID, ctx.Err())
	case <-timer.C:
		return fmt.Errorf("join process %s: %w", process.record.ID, context.DeadlineExceeded)
	}
}
