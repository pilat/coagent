package environment

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgent_DoneFollowsTheProgram(t *testing.T) {
	cancelled := make(chan struct{})
	release := make(chan struct{})
	service := New(nil, func(ctx context.Context, transport connect.Transport, token string) {
		assert.Nil(t, transport)
		assert.Equal(t, "tree token", token)
		<-ctx.Done()
		close(cancelled)
		<-release
	})
	a := service.StartAgent(nil, "tree token")
	t.Cleanup(func() { a.Stop() })
	a.Stop()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("program was not cancelled")
	}
	select {
	case <-a.Done():
		t.Fatal("Done closed before the program returned")
	default:
	}
	close(release)
	select {
	case <-a.Done():
	case <-time.After(time.Second):
		require.Fail(t, "program did not return")
	}
}
