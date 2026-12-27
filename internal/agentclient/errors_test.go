package agentclient

import (
	"context"
	"syscall"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"
)

func TestRestoreError_ABrokenConnectionIsNotACancellation(t *testing.T) {
	for _, cause := range []error{syscall.EPIPE, syscall.ECONNRESET} {
		err := restoreError(connect.NewError(connect.CodeCanceled, "connection broke").WithCause(cause))
		require.NotErrorIs(t, err, context.Canceled)
		require.EqualError(t, err, "connection broke")
	}
	local := connect.NewError(connect.CodeCanceled, "request canceled").WithCause(context.Canceled)
	require.ErrorIs(t, restoreError(local), context.Canceled)
	remote := connect.NewError(connect.CodeCanceled, "provider canceled").WithRemote()
	require.ErrorIs(t, restoreError(remote), context.Canceled)
}
