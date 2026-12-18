package builtin

import (
	"context"

	"github.com/pilat/coagent/internal/sessionwire"
)

// Spawner starts and tracks children; Spawn returns immediately so the caller
// can release its run slot before waiting for a foreground result.
type Spawner interface {
	Spawn(ctx context.Context, req sessionwire.SubagentSpawn) (sessionwire.SubagentResult, error)
	// Result and SendToChild treat a child outside callerID's descendants as unknown;
	// SendToChild returns the child's parent, which receives the child's result.
	Result(ctx context.Context, callerID, childID int64) (sessionwire.SubagentResult, error)
	SendToChild(ctx context.Context, callerID, childID int64, callID, msg string) (int64, error)
	StopChild(ctx context.Context, parentID, childID int64) (sessionwire.SubagentStop, error)
	LinkPending(ctx context.Context, parentID int64, taskCallID string) (bool, error)
}
