package daemon

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type preparedBoxesEnvironment struct {
	environment.Service
	prepared *atomic.Bool
}

type preparedBoxesStore struct {
	Store
	prepared *atomic.Bool
	read     atomic.Bool
}

func (e preparedBoxesEnvironment) PrepareBoxes(context.Context) error {
	e.prepared.Store(true)
	return nil
}

func (s *preparedBoxesStore) ListAllSessions(ctx context.Context) ([]*sessionwire.SessionRecord, error) {
	if !s.prepared.Load() {
		return nil, errors.New("recovery read sessions before boxes were prepared")
	}
	s.read.Store(true)
	return s.Store.ListAllSessions(ctx)
}

func TestStart_PreparesBoxesBeforeRecovery(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	var prepared atomic.Bool
	h.mgr.environments = preparedBoxesEnvironment{Service: h.mgr.environments, prepared: &prepared}
	store := &preparedBoxesStore{Store: h.mgr.store, prepared: &prepared}
	h.mgr.store = store
	require.NoError(t, h.mgr.Start(t.Context()))
	assert.True(t, prepared.Load())
	assert.True(t, store.read.Load())
}
