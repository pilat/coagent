//go:build integration && linux && amd64

package main

import (
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func (s *blindServer) restart(t *testing.T, id, processOwner int64, processID string) {
	t.Helper()
	defer s.check(t, "restart")
	f := s.fixture
	f.remember()
	f.signal(t, f.daemon.pid, syscall.SIGTERM)
	select {
	case <-f.daemon.done:
		require.NoError(t, f.daemon.err, "%s", f.logs.String())
	case <-time.After(15 * time.Second):
		t.Fatal("server did not stop")
	}
	s.check(t, "first server stopped")
	f.start(t)
	s.backgroundOutput(t, processOwner, processID, "interrupted")
	s.readTurn(t, id, "restart")
}
