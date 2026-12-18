package processsupervisor

import "github.com/pilat/coagent/internal/sessionwire"

const (
	admissionCandidate admissionClass = iota + 1
	admissionBackground
)

type admissionClass uint8

func (s *Supervisor) reserve(sessionID int64, spec Spec) (admissionClass, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.admissionClosedLocked(sessionID) {
		return 0, ErrClosed
	}

	class := admissionCandidate
	if spec.Advertise {
		class = admissionBackground

		if s.background[sessionID] >= BackgroundProcessLimit {
			return 0, ErrSlotLimit
		}

		s.background[sessionID]++
	} else {
		if s.candidates[sessionID] >= ForegroundCandidateLimit {
			return 0, ErrCandidateLimit
		}

		s.candidates[sessionID]++
	}

	s.live[sessionID]++

	return class, nil
}

func (s *Supervisor) releaseReservation(sessionID int64, class admissionClass) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.releaseLocked(sessionID, class)
}

func (s *Supervisor) releaseLocked(sessionID int64, class admissionClass) {
	s.live[sessionID]--
	if class == admissionBackground {
		s.background[sessionID]--
	} else {
		s.candidates[sessionID]--
	}

	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *Supervisor) track(process *Process) {
	s.mu.Lock()
	s.tracked[process.record.ID] = process

	intent := sessionwire.ProcessIntentNone
	if s.admissionClosedLocked(process.record.SessionID) {
		intent = sessionwire.ProcessIntentDaemonShutdown
		if !s.closed {
			intent = sessionwire.ProcessIntentSessionKilled
		}
	}

	s.mu.Unlock()

	if intent != sessionwire.ProcessIntentNone {
		process.stop(intent)
	}
}

func (s *Supervisor) admissionClosed(sessionID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.admissionClosedLocked(sessionID)
}

func (s *Supervisor) admissionClosedLocked(sessionID int64) bool {
	return s.closed || s.killed[sessionID]
}

func (s *Supervisor) releaseTracked(process *Process) {
	s.mu.Lock()
	defer s.mu.Unlock()

	select {
	case <-process.done:
		return
	default:
	}

	delete(s.tracked, process.record.ID)
	s.releaseLocked(process.record.SessionID, process.class)
	process.cancel()
	close(process.done)
}
