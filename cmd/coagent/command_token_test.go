package main

import (
	"context"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/egress"
	"github.com/pilat/coagent/internal/environment"
)

// The proxy itself answers a request for a loopback address, so the exchange needs no network.
const askEgress = `address=${http_proxy#http://}
exec 3<>"/dev/tcp/${address%:*}/${address#*:}"
printf 'GET http://127.0.0.1/ HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n' >&3
cat <&3`

func TestCommandMode_ItsTokenOpensOnlyTheEgressProxy(t *testing.T) {
	f := newCommandFixture(t)
	runtime := filepath.Join(f.home, coagenthome.DirName, coagenthome.RuntimeDirName)
	proxy, err := egress.New(nil, egress.Identity{}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, proxy.Close()) })
	serveCommandSocket(t, filepath.Join(runtime, coagenthome.EgressSocketFileName), proxy.Serve)
	agents := agentserver.New(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	t.Cleanup(func() { assert.NoError(t, agents.Close()) })
	agentSocket := filepath.Join(runtime, coagenthome.AgentSocketFileName)
	serveCommandSocket(t, agentSocket, agents.Serve)

	token := strings.Repeat("c", 64)
	ask := environment.Command{Program: "bash", Script: askEgress}
	proxy.Open(token, nil)
	end := f.runWithToken(t, token, ask)
	require.NoError(t, end.err)
	assert.Contains(t, end.stdout, "HTTP/1.1 403 Forbidden", end.stderr)

	transport, closeTransport := agentclient.NewTransport(agentSocket)
	defer closeTransport()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	err = agentclient.New(transport, token).Follow(ctx, func(*agentv1.AttachResponse) {
		t.Error("the agent socket admitted a command's token")
	})
	require.ErrorContains(t, err, "the agent's token is not valid")

	proxy.End(token)
	end = f.runWithToken(t, token, ask)
	require.NoError(t, end.err)
	assert.Empty(t, end.stdout, "an ended token still opens the way out")
}

func serveCommandSocket(t *testing.T, path string, serve func(net.Listener) error) {
	t.Helper()
	listener, err := net.Listen("unix", path)
	require.NoError(t, err)
	go func() { _ = serve(listener) }()
}
