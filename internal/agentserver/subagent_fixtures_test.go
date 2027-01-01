package agentserver

import (
	"context"
	"sync"

	"github.com/pilat/coagent/internal/sessionwire"
)

type protocolToolCall struct {
	method  string
	caller  int64
	target  int64
	callID  string
	text    string
	spawn   sessionwire.SubagentSpawn
	project protocolProjectCall
}

type protocolToolOwner struct {
	mu      sync.Mutex
	calls   []protocolToolCall
	err     error
	text    string
	result  sessionwire.SubagentResult
	stop    sessionwire.SubagentStop
	parent  int64
	pending bool
}

func (o *protocolToolOwner) Spawn(
	_ context.Context,
	request sessionwire.SubagentSpawn,
) (sessionwire.SubagentResult, error) {
	o.record(protocolToolCall{method: "Spawn", caller: request.ParentID, spawn: request})

	return o.result, o.err
}

func (o *protocolToolOwner) Result(_ context.Context, caller, child int64) (sessionwire.SubagentResult, error) {
	o.record(protocolToolCall{method: "Result", caller: caller, target: child})

	return o.result, o.err
}

func (o *protocolToolOwner) SendToChild(_ context.Context, caller, child int64, callID, message string) (int64, error) {
	o.record(protocolToolCall{
		method: "SendToChild",
		caller: caller,
		target: child,
		callID: callID,
		text:   message,
	})

	return o.parent, o.err
}

func (o *protocolToolOwner) StopChild(_ context.Context, caller, child int64) (sessionwire.SubagentStop, error) {
	o.record(protocolToolCall{method: "StopChild", caller: caller, target: child})

	return o.stop, o.err
}

func (o *protocolToolOwner) LinkPending(_ context.Context, caller int64, callID string) (bool, error) {
	o.record(protocolToolCall{method: "LinkPending", caller: caller, callID: callID})

	return o.pending, o.err
}

func (o *protocolToolOwner) record(call protocolToolCall) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.calls = append(o.calls, call)
}

func (o *protocolToolOwner) recorded() []protocolToolCall {
	o.mu.Lock()
	defer o.mu.Unlock()

	return append([]protocolToolCall(nil), o.calls...)
}

func (o *protocolToolOwner) reset() {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.calls = nil
}
