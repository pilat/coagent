package localapi

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
)

func TestWebReads_BackgroundProcessesTakeASubagent(t *testing.T) {
	f := newAPIFixture(t)
	inside, outside := f.webTree(t), f.webTree(t)
	app := f.appClient(t, "beta", inside.dir)
	for _, read := range rootReads(app) {
		if read.name != "ListBackgroundProcesses" && read.name != "GetBackgroundProcessOutput" {
			continue
		}
		require.NoError(t, read.call(t.Context(), inside.child), "%s accepts a subagent in scope", read.name)
		unknown := refusalMessage(t, read.call(t.Context(), unknownID))
		foreign := refusalMessage(t, read.call(t.Context(), outside.child))
		assert.Equal(t, strings.ReplaceAll(unknown, strconv.Itoa(unknownID), strconv.FormatInt(outside.child, 10)),
			foreign, "%s hides a foreign subagent", read.name)
	}
}

func TestWebReads_BackgroundProcessBounds(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	id := inProcessRoot(t, f, "alpha")
	sessions := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	for _, limit := range []int32{0, 101} {
		_, err := sessions.ListBackgroundProcesses(t.Context(), &coagentv1.ListBackgroundProcessesRequest{
			SessionId: id, Limit: limit,
		})
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "limit=%d", limit)
	}
	for _, maxBytes := range []int32{0, 1048577} {
		_, err := sessions.GetBackgroundProcessOutput(t.Context(), &coagentv1.GetBackgroundProcessOutputRequest{
			SessionId: id, ProcessId: "bgp_test", MaxBytes: maxBytes,
		})
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "max_bytes=%d", maxBytes)
	}
}

func TestWebReads_BackgroundProcessFields(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	id := inProcessRoot(t, f, "alpha")
	started := time.Date(2026, time.December, 7, 1, 0, 0, 0, time.UTC)
	deadline, ended := started.Add(time.Minute), started.Add(2*time.Second)
	exitCode := 0
	info := controllerapi.BackgroundProcessInfo{
		ID: "bgp_test", OwnerSessionID: id, State: "completed", StartedAt: started,
		DeadlineAt: deadline, EndedAt: &ended, ExitCode: &exitCode, OutputBytes: 123,
		ToolCall: &controllerapi.ToolCallInfo{ID: "call-7", Name: "Bash", Argument: "printf hello"},
	}
	running := controllerapi.BackgroundProcessInfo{
		ID: "bgp_running", OwnerSessionID: id, State: "running", StartedAt: started, DeadlineAt: deadline,
	}
	f.backend.processes = []controllerapi.BackgroundProcessInfo{info, running}
	f.backend.processesMore = true
	f.backend.processOutput = controllerapi.BackgroundProcessOutput{
		Process: info, Output: []byte{0xff, 'h', 'i', '\n'}, OmittedBytes: 119,
	}
	sessions := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	listed, err := sessions.ListBackgroundProcesses(t.Context(), &coagentv1.ListBackgroundProcessesRequest{
		SessionId: id, BeforeId: "bgp_cursor", Limit: 2,
	})
	require.NoError(t, err)
	require.Len(t, listed.GetProcesses(), 2)
	assert.True(t, listed.GetHasMore())
	zero := int32(0)
	want := &coagentv1.BackgroundProcess{
		Id: info.ID, OwnerSessionId: id, State: "completed", StartedAt: timestamppb.New(started),
		DeadlineAt: timestamppb.New(deadline), EndedAt: timestamppb.New(ended), ExitCode: &zero, OutputBytes: 123,
		ToolCall: &coagentv1.ToolCall{Id: "call-7", Name: "Bash", Argument: "printf hello"},
	}
	assert.True(t, proto.Equal(want, listed.GetProcesses()[0]), "all process fields are mapped")
	assert.Nil(t, listed.GetProcesses()[1].GetEndedAt())
	assert.Nil(t, listed.GetProcesses()[1].ExitCode)
	assert.Nil(t, listed.GetProcesses()[1].GetToolCall())
	require.NotNil(t, listed.GetProcesses()[0].ExitCode, "exit 0 is present")

	output, err := sessions.GetBackgroundProcessOutput(t.Context(), &coagentv1.GetBackgroundProcessOutputRequest{
		SessionId: id, ProcessId: info.ID, MaxBytes: 4,
	})
	require.NoError(t, err)
	assert.True(t, proto.Equal(want, output.GetProcess()), "the output read uses the same process mapping")
	assert.Equal(t, []byte{0xff, 'h', 'i', '\n'}, output.GetOutput())
	assert.EqualValues(t, 119, output.GetOmittedBytes())
	f.backend.mu.Lock()
	reads := append([]apiProcessRead(nil), f.backend.processReads...)
	f.backend.mu.Unlock()
	assert.Equal(t, []apiProcessRead{
		{sessionID: id, before: "bgp_cursor", limit: 2},
		{sessionID: id, processID: info.ID, maxBytes: 4},
	}, reads, "the generic reads forward the caller's bounds and cursor")
}
