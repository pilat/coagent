package agent

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestAgent_ReportsAPanicAndKeepsServing(t *testing.T) {
	s, build := newScriptedServer(t)
	var first atomic.Bool
	s.onCommit = func(_ context.Context, commit sessionwire.Commit) (*sessionwire.CommitResult, error) {
		if commit.ObserveBudget && first.CompareAndSwap(false, true) {
			panic("commit panic")
		}
		return &sessionwire.CommitResult{}, nil
	}
	a := New(s, build)
	cancel, done := startAgent(t, a)
	s.controls <- activateMessage(1)
	firstEnd := receive(t, s.ends)
	assert.True(t, firstEnd.report.Panicked)
	s.controls <- activateMessage(2)
	secondEnd := receive(t, s.ends)
	assert.Equal(t, int64(2), secondEnd.id)
	assert.False(t, secondEnd.report.Panicked)
	assert.Empty(t, secondEnd.report.OpenError)
	assert.Contains(t, secondEnd.report.RunError, "fixture model refused")
	cancel()
	receive(t, done)
}

func TestAgent_RunsSeveralSessionsAtOnce(t *testing.T) {
	s, build := newScriptedServer(t)
	entered := make(chan string, 2)
	s.onChat = func(ctx context.Context, request llmwire.Request) (*llmwire.Response, error) {
		entered <- request.Model
		<-ctx.Done()
		return nil, ctx.Err()
	}
	a := New(s, build)
	cancel, done := startAgent(t, a)
	s.controls <- activateMessage(1)
	s.controls <- activateMessage(2)
	receive(t, entered)
	receive(t, entered)
	s.controls <- stopMessage(1)
	s.controls <- stopMessage(2)
	first := receive(t, s.ends)
	second := receive(t, s.ends)
	assert.NotEqual(t, first.id, second.id)
	assert.False(t, first.report.Panicked)
	assert.False(t, second.report.Panicked)
	cancel()
	receive(t, done)
}

func TestAgent_LeavesOnlyAfterItsRunsAndResources(t *testing.T) {
	s, build := newScriptedServer(t)
	entered := make(chan struct{})
	cancelled := make(chan struct{})
	release := make(chan struct{})
	s.onChat = func(ctx context.Context, _ llmwire.Request) (*llmwire.Response, error) {
		close(entered)
		<-ctx.Done()
		close(cancelled)
		<-release
		return nil, ctx.Err()
	}
	a := New(s, build)
	cancel, done := startAgent(t, a)
	s.controls <- activateMessage(1)
	receive(t, entered)
	cancel()
	receive(t, cancelled)
	select {
	case <-done:
		t.Fatal("agent left while its run was still held")
	default:
	}
	close(release)
	receive(t, done)
	end := receive(t, s.ends)
	assert.Equal(t, int64(1), end.id)
	in := a.input(s.opening)
	_, _, err := sessionbuild.Build(t.Context(), in)
	require.ErrorContains(t, err, "session tool resources are closed")
}
