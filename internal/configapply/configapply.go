package configapply

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Service serializes configuration changes and requests restart after the applying run ends.
type Service struct {
	ops         configops.Service
	registered  []string
	key         [32]byte
	restart     chan struct{}
	mu          sync.Mutex
	claimed     bool
	appliedBy   int64
	restartSent bool
}

// New gives placeholders a process-local identity without retaining document state.
func New(ops configops.Service, registered []string) *Service {
	a := &Service{
		ops:     ops,
		restart: make(chan struct{}, 1),
	}
	_, _ = rand.Read(a.key[:])

	for _, value := range registered {
		if value = strings.TrimSpace(value); value != "" {
			a.registered = append(a.registered, value)
		}
	}

	slices.SortFunc(a.registered, func(left, right string) int { return len(right) - len(left) })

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
	a.mu.Lock()
	if a.claimed {
		a.mu.Unlock()

		return sessionwire.ConfigEdit{}, errors.New(
			"another config change is already being applied — make one change at a time",
		)
	}

	a.claimed = true
	a.mu.Unlock()

	applied := false
	defer func() {
		if !applied {
			a.mu.Lock()
			a.claimed = false
			a.mu.Unlock()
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
