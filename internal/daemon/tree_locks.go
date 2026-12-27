package daemon

import (
	"context"
	"fmt"
	"sync"
)

type treeLocks struct{ locks sync.Map }

type sessionTreeLock struct {
	token chan struct{}
}

func newSessionTreeLock() *sessionTreeLock {
	lock := &sessionTreeLock{token: make(chan struct{}, 1)}
	lock.token <- struct{}{}

	return lock
}

func (s *Service) lockSessionTree(ctx context.Context, sessionID int64) (func(), error) {
	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load session tree lock: %w", err)
	}

	return s.trees.lock(ctx, sessionRootID(record))
}

func (t *treeLocks) lock(ctx context.Context, rootID int64) (func(), error) {
	lock, err := t.lookup(rootID)
	if err != nil {
		return nil, err
	}

	return lock.acquire(ctx)
}

func (t *treeLocks) tryLock(rootID int64) (func(), bool) {
	lock, err := t.lookup(rootID)
	if err != nil {
		return nil, false
	}

	select {
	case <-lock.token:
		return func() { lock.token <- struct{}{} }, true
	default:
		return nil, false
	}
}

func (t *treeLocks) lookup(rootID int64) (*sessionTreeLock, error) {
	value, _ := t.locks.LoadOrStore(rootID, newSessionTreeLock())

	lock, ok := value.(*sessionTreeLock)
	if !ok {
		return nil, fmt.Errorf("invalid session tree lock for root %d", rootID)
	}

	return lock, nil
}

func (l *sessionTreeLock) acquire(ctx context.Context) (func(), error) {
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("acquire session tree lock: %w", ctx.Err())
	case <-l.token:
		return func() { l.token <- struct{}{} }, nil
	}
}
