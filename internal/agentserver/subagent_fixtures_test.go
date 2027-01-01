package agentserver

import (
	"context"
	"sync"

	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionwire"
)

type protocolToolCall struct {
	method  string
	caller  int64
	target  int64
	callID  string
	text    string
	latest  bool
	spawn   sessionwire.SubagentSpawn
	session orchestrator.SpawnRequest
	project protocolProjectCall
}

type protocolToolOwner struct {
	mu         sync.Mutex
	calls      []protocolToolCall
	err        error
	result     sessionwire.SubagentResult
	stop       sessionwire.SubagentStop
	entries    []orchestrator.Entry
	total      int
	parent     int64
	target     int64
	project    string
	unread     bool
	subscribed bool
	pending    bool
	page       orchestrator.Page
	ended      orchestrator.Ended
	text       string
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

func (o *protocolToolOwner) ListSessions(
	_ context.Context,
	caller int64,
	filter string,
) ([]orchestrator.Entry, int, error) {
	o.record(protocolToolCall{method: "ListSessions", caller: caller, text: filter})

	return o.entries, o.total, o.err
}

func (o *protocolToolOwner) SendToSession(
	_ context.Context,
	caller, target int64,
	message string,
) (int64, bool, error) {
	o.record(protocolToolCall{
		method: "SendToSession",
		caller: caller,
		target: target,
		text:   message,
	})

	return o.target, o.unread, o.err
}

func (o *protocolToolOwner) SpawnSession(
	_ context.Context,
	caller int64,
	request orchestrator.SpawnRequest,
) (int64, string, error) {
	o.record(protocolToolCall{method: "SpawnSession", caller: caller, session: request})

	return o.target, o.project, o.err
}

func (o *protocolToolOwner) ReadSession(
	_ context.Context,
	caller, target int64,
	latest bool,
) (orchestrator.Page, error) {
	o.record(protocolToolCall{
		method: "ReadSession",
		caller: caller,
		target: target,
		latest: latest,
	})

	return o.page, o.err
}

func (o *protocolToolOwner) Subscribe(_ context.Context, caller, target int64) (int64, bool, error) {
	o.record(protocolToolCall{method: "Subscribe", caller: caller, target: target})

	return o.target, o.unread, o.err
}

func (o *protocolToolOwner) Unsubscribe(_ context.Context, caller, target int64) (int64, bool, error) {
	o.record(protocolToolCall{method: "Unsubscribe", caller: caller, target: target})

	return o.target, o.subscribed, o.err
}

func (o *protocolToolOwner) StopSession(_ context.Context, caller, target int64) (orchestrator.Ended, error) {
	o.record(protocolToolCall{method: "StopSession", caller: caller, target: target})

	return o.ended, o.err
}

func (o *protocolToolOwner) KillSession(_ context.Context, caller, target int64) (orchestrator.Ended, error) {
	o.record(protocolToolCall{method: "KillSession", caller: caller, target: target})

	return o.ended, o.err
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
