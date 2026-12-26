package processsupervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

// Process retains one launch and its final ledger result after it leaves the supervisor's live set.
type Process struct {
	supervisor   *Supervisor
	ledger       Ledger
	record       sessionwire.Process
	cmd          *exec.Cmd
	guardian     *exec.Cmd
	leaseWriter  *os.File
	processGroup int
	collector    *collector
	class        admissionClass
	cancel       context.CancelFunc
	done         chan struct{}
	result       sessionwire.Process
	err          error
	intent       sessionwire.ProcessIntent
	reaped       bool
	recordAfter  <-chan struct{}
}

// Record returns immutable launch facts rather than a live view of the ledger.
func (p *Process) Record() sessionwire.Process { return p.record }

// Wait stops waiting at until or ctx cancellation without stopping the process.
// A true result means supervision ended; any finalization failure is returned as an error.
func (p *Process) Wait(ctx context.Context, until time.Time) (sessionwire.Process, bool, error) {
	timer := time.NewTimer(time.Until(until))
	defer timer.Stop()

	for {
		if err := ctx.Err(); err != nil {
			return sessionwire.Process{}, false, fmt.Errorf("wait for process %s: %w", p.record.ID, err)
		}

		select {
		case <-p.done:
			return p.result, true, p.err
		default:
		}

		select {
		case <-ctx.Done():
		case <-p.done:
		case <-timer.C:
			if err := ctx.Err(); err != nil {
				return sessionwire.Process{}, false, fmt.Errorf("wait for process %s: %w", p.record.ID, err)
			}

			select {
			case <-p.done:
				return p.result, true, p.err
			default:
				return p.record, false, nil
			}
		}
	}
}

func (p *Process) stop(intent sessionwire.ProcessIntent) {
	p.supervisor.mu.Lock()
	defer p.supervisor.mu.Unlock()

	if p.intent == sessionwire.ProcessIntentNone {
		p.intent = intent
	}

	if p.reaped {
		return
	}

	_ = killGroup(p.cmd)
}

func newProcess(supervisor *Supervisor, ledger Ledger, cancel context.CancelFunc) *Process {
	return &Process{
		supervisor: supervisor,
		ledger:     ledger,
		cancel:     cancel,
		done:       make(chan struct{}),
		err:        errors.New("process ended without a recorded result"),
	}
}
