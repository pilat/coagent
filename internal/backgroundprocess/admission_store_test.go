package backgroundprocess

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestInsertProcess_RefusedByTreeState(t *testing.T) {
	cases := []struct {
		status  string
		killed  bool
		allowed bool
	}{
		{status: "stopping"},
		{status: "stopped"},
		{status: "terminating"},
		{status: "killed"},
		{status: "active", killed: true},
		{status: "active", allowed: true},
		{status: "completed", allowed: true},
		{status: "suspended", allowed: true},
		{status: "error", allowed: true},
	}
	for _, tc := range cases {
		t.Run(tc.status+map[bool]string{true: "/killed"}[tc.killed], func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			ledger := newTestStore(t)
			var killedAt any
			if tc.killed {
				killedAt = time.Now().UTC()
			}
			_, err := ledger.(*store).db.ExecContext(
				ctx,
				"UPDATE sessions SET status = ?, killed_at = ? WHERE id = 1",
				tc.status,
				killedAt,
			)
			require.NoError(t, err)
			for _, owner := range []int64{1, 2} {
				now := time.Now().UTC()
				process := sessionwire.Process{
					ID:            tc.status + map[int64]string{1: "-root", 2: "-child"}[owner],
					SessionID:     owner,
					RootSessionID: 1,
					ToolCallID:    "call",
					OutputPath:    "/tmp/process.output",
					CreatedAt:     now,
					Deadline:      now.Add(time.Minute),
					State:         sessionwire.ProcessStateRunning,
				}
				err := ledger.InsertProcess(ctx, process)
				if tc.allowed {
					require.NoError(t, err)
				} else {
					require.ErrorContains(t, err, "session tree is being stopped")
				}
			}
			running, err := ledger.ListRunning(ctx)
			require.NoError(t, err)
			assert.Len(t, running, map[bool]int{true: 2, false: 0}[tc.allowed])
		})
	}
}
