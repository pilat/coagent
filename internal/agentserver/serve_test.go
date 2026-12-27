package agentserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/llmwire"
)

func TestServe_RefusesACallWithoutAToken(t *testing.T) {
	server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	path, closeServer := rawAgentSocket(t, server)
	defer closeServer()
	connection, err := net.Dial("unix", path)
	require.NoError(t, err)
	defer connection.Close()
	require.NoError(t, connection.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = fmt.Fprintf(
		connection,
		"POST %s HTTP/1.1\r\nHost: agent\r\nContent-Type: application/proto\r\nContent-Length: %d\r\nConnection: close\r\n\r\n",
		agentv1connect.SessionServiceListPendingProcedure,
		llmwire.MaxModelRequestBytes+1,
	)
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(connection), nil)
	require.NoError(t, err, "authentication must refuse the call before reading its body")
	defer response.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, response.StatusCode)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), "the agent's token is not valid")
}

func TestServe_LimitsAndCompression(t *testing.T) {
	server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	path, closeServer := rawAgentSocket(t, server)
	defer closeServer()
	large := strings.Repeat("x", llmwire.MaxModelRequestBytes-1024)
	headers := make(chan string, 2)
	server.OpenRun(1, ModelChoice{Model: "m", Client: &protocolModel{
		chat: func(ctx context.Context) (*llmwire.Response, error) {
			info, _ := connect.CallInfoForServerContext(ctx)
			headers <- info.RequestHeader().Get("Accept-Encoding")
			return &llmwire.Response{Text: large}, nil
		},
	}})
	defer endRun(server, 1)
	token := openTestTree(t, server, 1)
	transport, closeTransport := agentclient.NewTransport(path)
	defer closeTransport()
	client := agentv1connect.NewModelServiceClient(bearerClient(transport, token))
	data, err := json.Marshal(llmwire.Request{Model: "m", System: large})
	require.NoError(t, err)
	ctx, info := connect.NewClientContext(t.Context())
	response, err := client.Chat(ctx, &agentv1.ChatRequest{SessionId: 1, Request: data})
	require.NoError(t, err, "messages just under 32 MiB must pass in both directions")
	httpInfo, ok := connecthttp.ClientInfoForContext(ctx)
	require.True(t, ok)
	assert.Equal(t, "HTTP/1.1", httpInfo.ResponseProto())
	assert.Empty(t, info.ResponseHeader().Get("Content-Encoding"))
	var output llmwire.Response
	require.NoError(t, json.Unmarshal(response.GetResponse(), &output))
	assert.Equal(t, large, output.Text)
	assert.Equal(t, "identity", <-headers, "the agent must only accept uncompressed messages")
	oversized := &agentv1.ChatRequest{SessionId: 1, Request: make([]byte, llmwire.MaxModelRequestBytes+1)}
	_, err = client.Chat(t.Context(), oversized)
	assert.Equal(t, connect.CodeResourceExhausted, connect.CodeOf(err), "the client must refuse oversized sends")
	require.ErrorContains(t, err, "sendMaxBytes")
	rawClient := agentSocketHTTPClient(path)
	defer rawClient.CloseIdleConnections()
	encoded, err := proto.Marshal(oversized)
	require.NoError(t, err)
	request, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"http://agent"+agentv1connect.ModelServiceChatProcedure,
		bytes.NewReader(encoded),
	)
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/proto")
	request.Header.Set("Authorization", "Bearer "+token)
	raw, err := rawClient.Do(request)
	require.NoError(t, err)
	body, err := io.ReadAll(raw.Body)
	require.NoError(t, err)
	require.NoError(t, raw.Body.Close())
	assert.Contains(t, string(body), "resource_exhausted")
	probe := connecthttp.NewTransport(
		rawClient,
		"http://agent",
		connecthttp.WithReadMaxBytes(llmwire.MaxModelRequestBytes),
	)
	probeClient := agentv1connect.NewModelServiceClient(bearerClient(probe, token))
	ctx, info = connect.NewClientContext(t.Context())
	data, err = json.Marshal(llmwire.Request{Model: "m"})
	require.NoError(t, err)
	_, err = probeClient.Chat(ctx, &agentv1.ChatRequest{SessionId: 1, Request: data})
	require.NoError(t, err)
	assert.Equal(t, "gzip", <-headers, "the compression probe must request gzip")
	assert.Empty(t, info.ResponseHeader().Get("Content-Encoding"), "the server must not compress its answer")
}

func rawAgentSocket(t *testing.T, server *Server) (string, func()) {
	t.Helper()
	directory, err := os.MkdirTemp("/tmp", "agent-http-")
	require.NoError(t, err)
	path := filepath.Join(directory, "agent.sock")
	listener, err := net.Listen("unix", path)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	return path, func() {
		require.NoError(t, server.Close())
		require.NoError(t, <-done)
		require.NoError(t, os.RemoveAll(directory))
	}
}

func agentSocketHTTPClient(path string) *http.Client {
	return &http.Client{Transport: &http.Transport{
		DisableCompression: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", path)
		},
	}}
}
