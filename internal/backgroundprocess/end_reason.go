package backgroundprocess

import "fmt"

// EndReason describes the recorded cause of a terminal process.
func (p Process) EndReason() string {
	switch p.State {
	case StateFailed:
		if p.ExitCode != nil && *p.ExitCode >= 0 {
			return fmt.Sprintf("exited with code %d", *p.ExitCode)
		}

		return "ended by a signal, not by its deadline or a cancellation; which signal is not recorded"
	case StateTimedOut:
		return "killed at its " + p.Deadline.Sub(p.CreatedAt).String() + " deadline, the timeout of its bash call"
	case StateOutputLimitExceeded:
		return fmt.Sprintf("killed after printing more than %d MiB", MaxOutputBytes/(1024*1024))
	case StateOutputDrainTimeout:
		return "its output could not be collected to the end, so no exit code is recorded"
	case StateInterrupted:
		return "the coagent daemon stopped while it was running"
	case StateCancelled:
		if p.HostIntent == IntentAgentCancelled {
			return "cancelled with cancel_process"
		}

		return "cancelled because its session was stopped"
	case StateRunning, StateCompleted:
		return ""
	}

	return ""
}
