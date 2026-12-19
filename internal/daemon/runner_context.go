package daemon

import (
	"slices"

	"github.com/pilat/coagent/internal/sessionevent"
)

func (r *runner) Context() sessionevent.Context {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.projection == nil {
		return sessionevent.Context{}
	}

	return *r.projection
}

func (r *runner) SetContext(projection *sessionevent.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.projection = projection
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
