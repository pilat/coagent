package sessionwire

import "fmt"

// OutputPreview carries bounded captured text or the reason text is unavailable.
type OutputPreview struct {
	Status string `json:"status"`
	Text   string `json:"text"`
}

// ProcessEnd carries the observed exit and agent cause; an earlier ledger cause wins.
type ProcessEnd struct {
	State      ProcessState  `json:"state"`
	ExitCode   *int          `json:"exit_code"`
	HostIntent ProcessIntent `json:"host_intent"`
	OutputSize int64         `json:"output_size"`
	Preview    OutputPreview `json:"preview"`
}

// EndReason describes the recorded cause of a terminal process.
func (p Process) EndReason() string {
	switch p.State {
	case ProcessStateFailed:
		if p.ExitCode != nil && *p.ExitCode >= 0 {
			return fmt.Sprintf("exited with code %d", *p.ExitCode)
		}

		return "ended by a signal, not by its deadline or a cancellation; which signal is not recorded"
	case ProcessStateTimedOut:
		return "killed at its " + p.Deadline.Sub(p.CreatedAt).String() + " deadline, the timeout of its bash call"
	case ProcessStateOutputLimitExceeded:
		return fmt.Sprintf("killed after printing more than %d MiB", MaxProcessOutputBytes/(1024*1024))
	case ProcessStateOutputDrainTimeout:
		return "its output could not be collected to the end, so no exit code is recorded"
	case ProcessStateInterrupted:
		return "the coagent daemon or the agent process of this session stopped while it was running"
	case ProcessStateCancelled:
		if p.HostIntent == ProcessIntentAgentCancelled {
			return "cancelled with cancel_process"
		}

		return "cancelled because its session was stopped"
	case ProcessStateRunning, ProcessStateCompleted:
		return ""
	}

	return ""
}
