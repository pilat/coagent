package configapply

import (
	"context"
	"crypto/rand"
	"slices"
	"sync"

	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Service serializes configuration changes and requests restart after the applying run ends.
type Service struct {
	ops         configops.Service
	registered  []string
	secrets     []string
	key         [32]byte
	restart     chan struct{}
	mu          sync.Mutex
	claimed     bool
	appliedBy   int64
	restartSent bool
	rolledBack  bool
	booted      string // The revision the server started with.
}

// New gives placeholders a process-local identity without retaining document state.
func New(ops configops.Service, registered, secrets []string) *Service {
	a := &Service{
		ops:        ops,
		registered: slices.Clone(registered),
		secrets:    slices.Clone(secrets),
		restart:    make(chan struct{}, 1),
	}
	_, _ = rand.Read(a.key[:])

	return a
}

func (a *Service) Ops() configops.Service { return a.ops }

func (a *Service) Restart() <-chan struct{} { return a.restart }

// RestartIfApplied signals once, after the session that wrote the config finishes its run.
func (a *Service) RestartIfApplied(sessionID int64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.appliedBy == 0 || a.appliedBy != sessionID || a.restartSent {
		return
	}

	a.restartSent = true
	select {
	case a.restart <- struct{}{}:
	default:
	}
}

func (a *Service) apply(
	ctx context.Context,
	sessionID int64,
	staged *configops.Staged,
) (sessionwire.ConfigEdit, error) {
	if err := a.claim(); err != nil {
		return sessionwire.ConfigEdit{}, err
	}

	applied := false
	defer func() {
		if !applied {
			a.release()
		}
	}()

	if ctx.Err() != nil {
		return sessionwire.ConfigEdit{}, ctx.Err()
	}

	if v := a.ops.Commit(staged, configops.Pending{SessionID: sessionID}); v.Failed() {
		return sessionwire.ConfigEdit{Refusal: "Config change rejected — " + v.Reason()}, nil
	}

	a.mu.Lock()
	a.appliedBy = sessionID
	a.mu.Unlock()

	applied = true

	return sessionwire.ConfigEdit{Summary: staged.Summary}, nil
}
