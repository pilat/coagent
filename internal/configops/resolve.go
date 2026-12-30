package configops

import (
	"errors"
	"fmt"
)

// Outcome is what a boot that found a pending-apply marker concluded.
type Outcome struct {
	// Pending is the marker that was found, so the caller knows who to tell.
	Pending Pending
	// RolledBack means the config on disk is now the backup again and the caller
	// must re-run its startup validation against it.
	RolledBack bool
	// Verdict explains whether boot accepted, rolled back, or never saw the write.
	Verdict Verdict
}

// ResolvePending checks boot validation and restores the backup when it fails.
// The caller clears the marker after recording any rollback notice.
func (s *svc) ResolvePending(p Pending, bootErr error) (Outcome, error) {
	out := Outcome{Pending: p}

	hash, err := s.ConfigHash()
	if err != nil {
		return out, err
	}

	switch {
	case hash != p.NewHash && s.refusedBefore(p, hash):
		// An earlier boot went back and then failed as well, so nobody has been told yet.
		out.RolledBack = true
		out.Verdict = Reject("", errors.New("an earlier start could not use the new config, so it was rolled back"))
	case hash != p.NewHash:
		// The write never landed. Nothing to roll back — the file on disk is
		// still the one that was working.
		out.Verdict = Reject("", errors.New("apply interrupted before it was written — config unchanged"))
	case bootErr == nil:
		out.Verdict = OKWith()
	default:
		if rbErr := s.Rollback(p); rbErr != nil {
			return out, fmt.Errorf("rollback after failed boot %w: %w", bootErr, rbErr)
		}

		out.RolledBack = true
		out.Verdict = Reject(
			"",
			fmt.Errorf("the daemon could not start on the new config, so it was rolled back: %w", bootErr),
		)
	}

	return out, nil
}
