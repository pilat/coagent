package daemon

import "github.com/pilat/coagent/internal/sessionevent"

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
