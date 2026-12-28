package egress

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type connectionContextKey struct{}

func TestClientConn_ContextFollowsItsServerAndClose(t *testing.T) {
	for _, mode := range []string{"connection_closed", "server_cancelled", "already_closed"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			parent, cancel := context.WithTimeout(
				context.WithValue(t.Context(), connectionContextKey{}, "server"), time.Minute,
			)
			defer cancel()
			conn := &clientConn{closed: make(chan struct{})}
			if mode == "already_closed" {
				close(conn.closed)
			}
			ctx := conn.context(parent)
			assert.Equal(t, "server", ctx.Value(connectionContextKey{}))
			deadline, hasDeadline := ctx.Deadline()
			parentDeadline, _ := parent.Deadline()
			assert.True(t, hasDeadline)
			assert.Equal(t, parentDeadline, deadline)
			switch mode {
			case "connection_closed":
				close(conn.closed)
			case "server_cancelled":
				cancel()
			}
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
				t.Fatal("connection context did not end")
			}
			require.ErrorIs(t, ctx.Err(), context.Canceled)
		})
	}
}
