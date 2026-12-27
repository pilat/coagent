package processsupervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

// RecoverProcesses returns previews only after every old group is confirmed gone; ctx bounds confirmation.
// It leaves ledger rows unchanged and returns no previews if any group cannot be confirmed.
func (s *Supervisor) RecoverProcesses(
	ctx context.Context,
	processes []sessionwire.Process,
) (map[string]sessionwire.OutputPreview, error) {
	joinErrors := make([]error, len(processes))
	var joins sync.WaitGroup

	for i, process := range processes {
		joins.Go(func() { joinErrors[i] = waitForGuardRelease(ctx, process.OutputPath+".guard") })
	}

	joins.Wait()

	for i, err := range joinErrors {
		if err != nil {
			return nil, fmt.Errorf("join old process group %s: %w", processes[i].ID, err)
		}
	}

	previews := make(map[string]sessionwire.OutputPreview, len(processes))
	for _, process := range processes {
		previews[process.ID] = OutputPreview(process.OutputPath)
	}

	return previews, nil
}

func waitForGuardRelease(ctx context.Context, path string) error {
	guard, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("open guard: %w", err)
	}

	defer guard.Close()

	deadline := time.Now().Add(joinGrace)

	for {
		err := syscall.Flock(int(guard.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			_ = syscall.Flock(int(guard.Fd()), syscall.LOCK_UN)

			return nil
		}

		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
			return fmt.Errorf("lock guard: %w", err)
		}

		if time.Now().After(deadline) {
			return context.DeadlineExceeded
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}
