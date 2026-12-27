package agentserver

import (
	"context"
	"sync"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

type protocolLedgerCall struct {
	method  string
	caller  int64
	project *int64
	id      int64
	name    string
	text    string
	callID  string
	inputID int64
	cron    string
	fresh   bool
	enabled bool
	wakeAt  time.Time
	server  sessionwire.MCPServer
	root    *sessionwire.SessionRecord
	limits  sessionwire.BudgetLimits
}

type protocolLedgers struct {
	mu        sync.Mutex
	calls     []protocolLedgerCall
	err       error
	created   sessionwire.CreatedSchedule
	schedules []sessionwire.Schedule
	memoryID  int64
	memories  []sessionwire.Memory
	globals   []sessionwire.MCPServer
	project   []sessionwire.MCPServer
	pending   bool
	budget    sessionwire.Budget
	found     bool
	change    sessionwire.BudgetChange
}

type protocolLedgerStore struct {
	*protocolStore
	owner *protocolLedgers
}

func (s *protocolLedgerStore) HasPendingBackgroundWait(_ context.Context, caller int64) (bool, error) {
	s.owner.record(protocolLedgerCall{
		method: "HasPendingBackgroundWait",
		caller: caller,
	})

	return s.owner.pending, s.owner.err
}

func (o *protocolLedgers) AddSleep(
	_ context.Context,
	caller int64,
	callID string,
	wakeAt time.Time,
	result string,
) (sessionwire.CreatedSchedule, error) {
	o.record(protocolLedgerCall{
		method: "AddSleep",
		caller: caller,
		callID: callID,
		wakeAt: wakeAt,
		text:   result,
	})

	return o.created, o.err
}

func (o *protocolLedgers) AddRecurring(
	_ context.Context,
	caller int64,
	cron string,
	text string,
	fresh bool,
) (sessionwire.CreatedSchedule, error) {
	o.record(protocolLedgerCall{
		method: "AddRecurring",
		caller: caller,
		cron:   cron,
		text:   text,
		fresh:  fresh,
	})

	return o.created, o.err
}

func (o *protocolLedgers) ListSchedules(_ context.Context, caller int64) ([]sessionwire.Schedule, error) {
	o.record(protocolLedgerCall{
		method: "ListSchedules",
		caller: caller,
	})

	return o.schedules, o.err
}

func (o *protocolLedgers) RemoveSchedule(_ context.Context, caller int64, id int64) error {
	o.record(protocolLedgerCall{
		method: "RemoveSchedule",
		caller: caller,
		id:     id,
	})

	return o.err
}

func (o *protocolLedgers) SaveMemory(_ context.Context, project int64, text string) (int64, error) {
	o.record(protocolLedgerCall{
		method:  "SaveMemory",
		project: &project,
		text:    text,
	})

	return o.memoryID, o.err
}

func (o *protocolLedgers) DeleteMemory(_ context.Context, project int64, id int64) error {
	o.record(protocolLedgerCall{
		method:  "DeleteMemory",
		project: &project,
		id:      id,
	})

	return o.err
}

func (o *protocolLedgers) ListMemoryTexts(_ context.Context, project int64) ([]sessionwire.Memory, error) {
	o.record(protocolLedgerCall{
		method:  "ListMemoryTexts",
		project: &project,
	})

	return o.memories, o.err
}

func (o *protocolLedgers) Add(_ context.Context, project *int64, server sessionwire.MCPServer) error {
	o.record(protocolLedgerCall{
		method:  "Add",
		project: project,
		server:  server,
	})

	return o.err
}

func (o *protocolLedgers) Remove(_ context.Context, project *int64, name string) error {
	o.record(protocolLedgerCall{
		method:  "Remove",
		project: project,
		name:    name,
	})

	return o.err
}

func (o *protocolLedgers) SetEnabled(_ context.Context, project *int64, name string, enabled bool) error {
	o.record(protocolLedgerCall{
		method:  "SetEnabled",
		project: project,
		name:    name,
		enabled: enabled,
	})

	return o.err
}

func (o *protocolLedgers) ListAll(
	_ context.Context,
	project int64,
) ([]sessionwire.MCPServer, []sessionwire.MCPServer, error) {
	o.record(protocolLedgerCall{
		method:  "ListAll",
		project: &project,
	})

	return o.globals, o.project, o.err
}

func (o *protocolLedgers) ListForProject(_ context.Context, project int64) ([]sessionwire.MCPServer, error) {
	o.record(protocolLedgerCall{method: "ListForProject", project: &project})
	definitions := append(append([]sessionwire.MCPServer(nil), o.globals...), o.project...)
	var enabled []sessionwire.MCPServer
	for _, definition := range definitions {
		if definition.Enabled {
			enabled = append(enabled, definition)
		}
	}

	return enabled, o.err
}

func (o *protocolLedgers) GetBudget(_ context.Context, rootID int64) (sessionwire.Budget, bool, error) {
	o.record(protocolLedgerCall{
		method: "GetBudget",
		caller: rootID,
	})

	return o.budget, o.found, o.err
}

func (o *protocolLedgers) ArmBudget(
	_ context.Context,
	root *sessionwire.SessionRecord,
	inputID int64,
	limits sessionwire.BudgetLimits,
) (sessionwire.BudgetChange, error) {
	o.record(protocolLedgerCall{
		method:  "ArmBudget",
		root:    root,
		inputID: inputID,
		limits:  limits,
	})

	return o.change, o.err
}

func (o *protocolLedgers) ClearBudget(
	_ context.Context,
	rootID int64,
	inputID int64,
) (sessionwire.BudgetChange, error) {
	o.record(protocolLedgerCall{
		method:  "ClearBudget",
		caller:  rootID,
		inputID: inputID,
	})

	return o.change, o.err
}

func (o *protocolLedgers) record(call protocolLedgerCall) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.calls = append(o.calls, call)
}

func (o *protocolLedgers) recorded() []protocolLedgerCall {
	o.mu.Lock()
	defer o.mu.Unlock()

	return append([]protocolLedgerCall(nil), o.calls...)
}

func (o *protocolLedgers) reset() {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.calls = nil
}
