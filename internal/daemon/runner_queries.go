package daemon

import "slices"

func (s *runnerSet) load(id int64) (*runner, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	r, ok := s.byID[id]

	return r, ok
}

func (s *runnerSet) among(ids []int64) []*runner {
	s.mu.Lock()
	defer s.mu.Unlock()

	var runners []*runner

	for _, id := range slices.Sorted(slices.Values(ids)) {
		if rs := s.byID[id]; rs != nil {
			runners = append(runners, rs)
		}
	}

	return runners
}

func (s *runnerSet) freeSlots() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return maxTotal - s.running
}

func (s *runnerSet) waitingForAdmission(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.ContainsFunc(s.waiting, func(w waitingRunner) bool { return w.sessionID == id })
}

func (s *runnerSet) hasAdmissible() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.ContainsFunc(s.waiting, func(w waitingRunner) bool { return s.canAdmit(w.child, w.parentID) })
}

func (s *runnerSet) canAdmit(child bool, parentID int64) bool {
	return !s.closed && s.running < maxTotal &&
		(!child || s.children < maxChildren && s.perParent[parentID] < maxPerParent)
}

func (s *runnerSet) deferAnnounced(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.deferred[id]
}
