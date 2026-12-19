package tool

import "context"

// callIDKey carries the tool_call id of the in-flight tool call through context,
// set per-goroutine in executeToolCall so concurrent calls never share an id.
type callIDKey struct{}

type openCommandKey struct{}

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

// WithOpenCommand carries the server's last reported command turn for early refusal.
func WithOpenCommand(ctx context.Context, command string) context.Context {
	return context.WithValue(ctx, openCommandKey{}, command)
}

// CommandOpen reports the command turn without conferring authority on a call.
func CommandOpen(ctx context.Context, command string) bool {
	open, ok := ctx.Value(openCommandKey{}).(string)

	return ok && command != "" && open == command
}
