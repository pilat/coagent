//go:build integration && linux

package main

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/coagenthome"
)

func TestHarnessE2E_ConfigurationRestartAnnouncesEndingBeforeAPIDrain(t *testing.T) {
	f := newProcessFixture(t)
	f.start(t)
	client := coagentv1connect.NewPipelineServiceClient(f.client)
	id := processStartRestartCommand(t, f, client)
	processAwaitDeploy(t, f, client, id)
	children := f.remember()
	control := filepath.Join(f.home, coagenthome.DirName, coagenthome.SocketFileName)
	before, ok := tryStatus(control)
	require.True(t, ok)
	processHoldAPIRequest(t, f)
	processApplyNextImage(t, f)
	require.Eventually(t, func() bool {
		_, err := os.Stat(control)
		return os.IsNotExist(err)
	}, 10*time.Second, 5*time.Millisecond, "local API shutdown did not begin")
	for _, pid := range children {
		if processParent(pid) == f.daemon.pid {
			f.signal(t, pid, syscall.SIGTERM)
		}
	}
	waitForConfigurationRestart(t, f, before.GetBootId())
	processAssertGone(t, children)
	processAssertRestartCommand(t, f, client, id)
}

func processHoldAPIRequest(t *testing.T, f *processFixture) {
	t.Helper()
	socket := filepath.Join(f.home, coagenthome.DirName, coagenthome.APISocketFileName)
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "unix", socket)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	_, err = fmt.Fprintf(conn, "POST /coagent.v1.ConfigurationService/GetConfiguration HTTP/1.1\r\n"+
		"Host: localapi\r\nAuthorization: Bearer %s\r\nContent-Type: application/json\r\n"+
		"Content-Length: 100000\r\nExpect: 100-continue\r\n\r\n", f.token)
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodPost})
	require.NoError(t, err)
	require.Equal(t, http.StatusContinue, response.StatusCode, "the API must be waiting for this request body")
	require.NoError(t, response.Body.Close())
}

func processApplyNextImage(t *testing.T, f *processFixture) {
	t.Helper()
	configuration := coagentv1connect.NewConfigurationServiceClient(f.client)
	before, err := configuration.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	saved, err := configuration.ChangeConfiguration(t.Context(), &coagentv1.ChangeConfigurationRequest{
		Revision: before.GetRevision(),
		Change:   &coagentv1.ChangeConfigurationRequest_DefaultBoxImage{DefaultBoxImage: "fixture/box:next"},
	})
	require.NoError(t, err)
	_, err = configuration.ApplyConfiguration(t.Context(), &coagentv1.ApplyConfigurationRequest{
		Revision: saved.GetRevision(),
	})
	require.NoError(t, err)
}

func processAssertRestartCommand(
	t *testing.T,
	f *processFixture,
	client coagentv1connect.PipelineServiceClient,
	id int64,
) {
	t.Helper()
	var run *coagentv1.Run
	require.Eventually(t, func() bool {
		response, err := client.GetRun(t.Context(), &coagentv1.GetRunRequest{RunId: id})
		require.NoError(t, err)
		run = response.GetRun()
		return run.GetState() != coagentv1.RunState_RUN_STATE_RUNNING
	}, 30*time.Second, 20*time.Millisecond, "%s", f.logs.String())
	require.Equal(t, coagentv1.RunState_RUN_STATE_SUCCEEDED, run.GetState())
	require.Len(t, run.GetExecutions(), 2)
	assert.Equal(t, "interrupted by a restart of the server", run.GetExecutions()[0].GetReason())
	for _, name := range []string{"deploy", "rollback"} {
		data, err := os.ReadFile(filepath.Join(f.project, name))
		require.NoError(t, err)
		assert.Equal(t, name+"\n", string(data))
	}
}
