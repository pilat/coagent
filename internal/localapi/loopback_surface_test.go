package localapi

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
)

func TestLoopback_KeepsTheAPISocketGuarantees(t *testing.T) {
	f := newAPIFixture(t)
	listener, _ := loopbackListener(t)
	h := f.serveLoopback(t, listener, []string{"http://localhost:5173"})
	client := fixtureHTTPClient(t, "tcp", h.addr)
	_, port, err := net.SplitHostPort(h.addr)
	require.NoError(t, err)
	for _, tc := range []struct {
		name, method, path, host, origin, body string
		token                                  bool
		status                                 int
		// The guard refuses before any CORS header is set.
		refused bool
	}{
		{name: "list without token", path: "/coagent.v1.SessionService/ListSessions", status: 401},
		{name: "list with token", path: "/coagent.v1.SessionService/ListSessions", token: true, status: 200},
		{name: "pipelines without token", path: "/coagent.v1.PipelineService/ListPipelines", status: 401},
		{name: "pipelines with token", path: "/coagent.v1.PipelineService/ListPipelines", token: true, status: 200},
		{name: "status with token", path: "/coagent.v1.DaemonService/GetStatus", token: true, status: 404},
		{name: "status without token", path: "/coagent.v1.DaemonService/GetStatus", status: 401},
		{name: "unknown with token", path: "/nope.Service/Missing", token: true, status: 404},
		{name: "unknown without token", path: "/nope.Service/Missing", status: 401},
		{name: "general options", method: "OPTIONS", path: "*", status: 401},
		{name: "get root", method: "GET", path: "/", status: 200, body: "web client"},
		{name: "get root with another host", method: "GET", path: "/", host: "evil.example:" + port, status: 403, refused: true},
		{
			name: "get root from an unlisted origin", method: "GET", path: "/",
			origin: "https://evil.example", status: 403, refused: true,
		},
		{name: "get list without token", method: "GET", path: "/coagent.v1.SessionService/ListSessions", status: 401},
		{
			name: "browser auth refusal", path: "/coagent.v1.SessionService/ListSessions",
			origin: "http://localhost:5173", status: 401,
		},
		{
			name: "list from the listener's own address", path: "/coagent.v1.SessionService/ListSessions",
			origin: "http://" + h.addr, token: true, status: 200,
		},
		{
			name: "list from the listener's localhost origin", path: "/coagent.v1.SessionService/ListSessions",
			origin: "http://localhost:" + port, token: true, status: 200,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			method := tc.method
			if method == "" {
				method = http.MethodPost
			}
			req, err := http.NewRequestWithContext(t.Context(), method, "http://"+h.addr+"/", strings.NewReader("{}"))
			require.NoError(t, err)
			if tc.path == "*" {
				req.URL.Opaque = "*"
			} else {
				req.URL.Path = tc.path
			}
			if tc.host != "" {
				req.Host = tc.host
			}
			req.Header.Set("Content-Type", "application/json")
			if tc.token {
				req.Header.Set("Authorization", "Bearer "+f.tokens["alpha"])
			}
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			response, err := client.Do(req)
			require.NoError(t, err)
			defer func() { _ = response.Body.Close() }()
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			assert.Equal(t, tc.status, response.StatusCode)
			allowOrigin := tc.origin
			if tc.refused {
				allowOrigin = ""
			}
			assert.Equal(t, allowOrigin, response.Header.Get("Access-Control-Allow-Origin"))
			assert.Empty(t, response.Header.Get("Access-Control-Allow-Credentials"))
			if tc.body != "" {
				assert.Equal(t, tc.body, string(body))
			}
		})
	}
}

func TestLoopback_RemovesTheBearerFromTheHTTPRequest(t *testing.T) {
	f := newAPIFixture(t)
	listener, addr := loopbackListener(t)
	h := f.serveLoopback(t, listener, nil)
	body := strings.NewReader(fmt.Sprintf(`{"work_dir":%q}`, t.TempDir()))
	request := httptest.NewRequest(http.MethodPost, "/coagent.v1.SessionService/CreateSession", body)
	request.Host = addr
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+f.tokens["alpha"])
	response := httptest.NewRecorder()
	h.srv.loopback.Handler.ServeHTTP(response, request)
	require.Equal(t, http.StatusOK, response.Code)
	assert.Empty(t, request.Header.Get("Authorization"))
}

func TestLoopback_AppKeepsNoChat(t *testing.T) {
	f := newAPIFixture(t)
	f.entries[0].Control = f.factory.ForApp("alpha", nil)
	listener, _ := loopbackListener(t)
	h := f.serveLoopback(t, listener, []string{"http://localhost:5173"})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	chat := coagentv1connect.NewChatServiceClient(h.tcpClient(t, "Bearer "+f.tokens["alpha"], "http://localhost:5173"))
	_, err := chat.BindChat(ctx, &coagentv1.BindChatRequest{ChatId: "chat"})
	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.Contains(t, err.Error(), "an app keeps no chat; follow a root with TailOutput")
}
