package egress

import (
	"context"
	"crypto/tls"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/logger"
)

func TestProxy_RefusesAnotherHostInTheTunnel(t *testing.T) {
	var calls atomic.Int32
	f := newListedFixture(t, nil, func(http.ResponseWriter, *http.Request) { calls.Add(1) })
	for _, raw := range []string{
		"GET / HTTP/1.1\r\nHost: api.example.test\r\n\r\n",
		"GET / HTTP/1.1\r\nHost: git.example.test:8443\r\n\r\n",
		"GET https://git.example.test/ HTTP/1.1\r\nHost: git.example.test\r\n\r\n",
		"GET https://api.example.test/ HTTP/1.1\r\nHost: git.example.test\r\n\r\n",
		"CONNECT api.example.test:443 HTTP/1.1\r\nHost: api.example.test:443\r\n\r\n",
	} {
		response := listedResponse(t, f.listed(t, testToken), raw)
		assert.Equal(t, http.StatusMisdirectedRequest, response.StatusCode)
		assert.Contains(t, readBody(t, response), "coagent: ")
	}
	assert.Zero(t, calls.Load())
}

func TestProxy_RefusesTraceToAListedHost(t *testing.T) {
	for _, method := range []string{http.MethodTrace, "Trace", "trace"} {
		t.Run(method, func(t *testing.T) {
			var calls atomic.Int32
			f := newListedFixture(t, nil, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/plain")
				calls.Add(1)
				if strings.EqualFold(r.Method, http.MethodTrace) {
					_, _ = io.WriteString(w, html.EscapeString(r.Header.Get("Authorization")))
				}
			})
			response := listedResponse(
				t,
				f.listed(t, testToken),
				method+" / HTTP/1.1\r\nHost: "+listedTestHost+"\r\nAuthorization: Bearer "+f.keys["BOX_VALUE"]+"\r\n\r\n",
			)
			assert.Equal(t, http.StatusMethodNotAllowed, response.StatusCode)
			assert.NotContains(t, readBody(t, response), strings.Repeat("sample", 3))
			assert.Zero(t, calls.Load())
		})
	}
}

func TestProxy_RefusesEarlyDataForAListedTunnel(t *testing.T) {
	f := newSecretProxyFixture(t, []Secret{{
		Name: "BOX_VALUE", Value: strings.Repeat("sample", 3), Hosts: []string{listedTestHost},
	}})
	core, logs := observer.New(zap.DebugLevel)
	f.proxy.http.ErrorLog = zap.NewStdLog(zap.New(core))
	done := make(chan struct{})
	handler := f.proxy.http.Handler
	f.proxy.http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		handler.ServeHTTP(w, r)
	})
	client := f.conn(t, testToken)
	_, err := io.WriteString(
		client,
		"CONNECT "+listedTestHost+":443 HTTP/1.1\r\nHost: "+listedTestHost+":443\r\n\r\nearly data",
	)
	require.NoError(t, err)
	requireClosed(t, client)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("listed tunnel handoff did not end")
	}
	assert.Empty(t, logs.All(), "the failed handoff wrote an HTTP response after hijacking")
}

func TestProxy_ErrorsHoldNoSecret(t *testing.T) {
	for _, mode := range []string{"unknown_authority", "wrong_server_name", "private_address", "invalid_header", "upgrade"} {
		t.Run(mode, func(t *testing.T) {
			core, logs := observer.New(zap.DebugLevel)
			previous := logger.L
			logger.L = zap.New(core)
			t.Cleanup(func() { logger.L = previous })
			var calls atomic.Int32
			value := strings.Repeat("sample", 3)
			if mode == "invalid_header" {
				value += "\n"
			}
			if mode == "upgrade" {
				value += `"\`
			}
			f := newListedFixture(t, []Secret{{Name: "BOX_VALUE", Value: value, Hosts: []string{listedTestHost}}},
				func(w http.ResponseWriter, _ *http.Request) {
					calls.Add(1)
					w.Header().Set("Connection", "Upgrade")
					w.Header().Set("Upgrade", "another-protocol")
					w.WriteHeader(http.StatusSwitchingProtocols)
				})
			transport := f.proxy.exchange.Transport.(*http.Transport)
			status := http.StatusBadGateway
			switch mode {
			case "unknown_authority":
				transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
			case "wrong_server_name":
				transport.TLSClientConfig.ServerName = "wrong.example.test"
			case "private_address":
				status = http.StatusForbidden
				f.proxy.dial = func(context.Context, string, string) (net.Conn, error) {
					return nil, refusePrivate(netip.MustParseAddr("10.0.5.7"))
				}
			}
			request := listedGet(f.keys["BOX_VALUE"])
			if mode == "upgrade" {
				request = "GET / HTTP/1.1\r\nHost: " + listedTestHost + "\r\nConnection: Upgrade\r\nUpgrade: " + f.keys["BOX_VALUE"] + "\r\n\r\n"
			}
			response := listedResponse(t, f.listed(t, testToken), request)
			assert.Equal(t, status, response.StatusCode)
			body := readBody(t, response)
			assert.Contains(t, body, listedTestHost)
			assert.NotContains(t, body, "10.0.5.7")
			assert.NotContains(t, body, value)
			escaped := strconv.Quote(value)
			escaped = escaped[1 : len(escaped)-1]
			assert.NotContains(t, body, escaped)
			if mode == "invalid_header" {
				require.Len(t, logs.FilterMessage("request_failed").All(), 1)
				assert.Contains(t, fmt.Sprint(logs.All()[0].ContextMap()["error"]), "invalid header field value")
			}
			for _, entry := range logs.All() {
				assert.NotContains(t, entry.Message, value)
				assert.NotContains(t, entry.Message, escaped)
				for _, field := range entry.ContextMap() {
					assert.NotContains(t, fmt.Sprint(field), value)
					assert.NotContains(t, fmt.Sprint(field), escaped)
				}
			}
			if mode == "upgrade" {
				assert.EqualValues(t, 1, calls.Load())
			} else {
				assert.Zero(t, calls.Load())
			}
		})
	}
}

func TestProxy_RefusesAListedHostOnAPrivateAddress(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "10.0.5.7", "169.254.169.254", "100.64.0.1", "::1"} {
		t.Run(address, func(t *testing.T) {
			f := newListedFixture(
				t,
				nil,
				func(http.ResponseWriter, *http.Request) { t.Error("private host received a request") },
			)
			f.proxy.dial = func(context.Context, string, string) (net.Conn, error) {
				return nil, refusePrivate(netip.MustParseAddr(address))
			}
			response := listedResponse(t, f.listed(t, testToken), listedGet(f.keys["BOX_VALUE"]))
			assert.Equal(t, http.StatusForbidden, response.StatusCode)
			body := readBody(t, response)
			assert.Contains(t, body, listedTestHost)
			assert.NotContains(t, body, address)
		})
	}
}
