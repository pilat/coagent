package tool

import (
	"context"
	"slices"
)

// callIDKey carries the tool_call id of the in-flight tool call through context,
// set per-goroutine in executeToolCall so concurrent calls never share an id.
type callIDKey struct{}

type activationKey struct{}

// ActivationGrant is the one-turn authority the running session holds in memory.
// ToolIDs lists every tool declaring Command; one successful mutation spends it.
type ActivationGrant struct {
	SessionID int64
	InputID   int64
	ToolIDs   []string
	Command   string
}

// WithCallID returns a context carrying the given tool_call id.
func WithCallID(ctx context.Context, callID string) context.Context {
	return context.WithValue(ctx, callIDKey{}, callID)
}

// CallIDFromContext returns the tool_call id set by WithCallID, or "" if absent.
func CallIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(callIDKey{}).(string); ok {
		return v
	}

	return ""
}

func WithActivationGrant(ctx context.Context, grant ActivationGrant) context.Context {
	return context.WithValue(ctx, activationKey{}, grant)
}

func ActivationGrantFromContext(ctx context.Context) (ActivationGrant, bool) {
	grant, ok := ctx.Value(activationKey{}).(ActivationGrant)

	return grant, ok
}

// ActivationGranted is the execution-time grant check every gated mutation runs:
// ctx must carry sessionID's grant of command naming toolID.
func ActivationGranted(ctx context.Context, sessionID int64, toolID, command string) bool {
	grant, ok := ActivationGrantFromContext(ctx)

	return ok && sessionID > 0 && grant.SessionID == sessionID && grant.Command == command &&
		slices.Contains(grant.ToolIDs, toolID)
}
