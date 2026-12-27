package processsupervisor

import (
	"context"
	"fmt"
)

// Advertise trades a candidate slot for an advertised slot; an already ended process returns false.
// A successful ledger advertisement stays true if the process ends while the call is in flight.
func (s *Processes) Advertise(ctx context.Context, process *Process) (bool, error) {
	supervisor := s.supervisor
	supervisor.mu.Lock()

	if supervisor.tracked[process.record.ID] == nil {
		supervisor.mu.Unlock()
		return false, nil
	}

	reserved := process.class == admissionCandidate
	if reserved && supervisor.background[s.sessionID] >= BackgroundProcessLimit {
		supervisor.mu.Unlock()
		return false, ErrSlotLimit
	}

	if reserved {
		supervisor.background[s.sessionID]++
	}

	supervisor.mu.Unlock()

	advertised, err := s.ledger.AdvertiseProcess(ctx, s.sessionID, process.record.ID)
	if reserved {
		s.finishPromotion(process, advertised)
	}

	if err != nil {
		return false, fmt.Errorf("advertise process: %w", err)
	}

	return advertised, nil
}

func (s *Processes) finishPromotion(process *Process, advertised bool) {
	supervisor := s.supervisor
	supervisor.mu.Lock()
	defer supervisor.mu.Unlock()

	if advertised && supervisor.tracked[process.record.ID] != nil {
		supervisor.candidates[s.sessionID]--
		process.class = admissionBackground

		return
	}

	supervisor.background[s.sessionID]--
}
