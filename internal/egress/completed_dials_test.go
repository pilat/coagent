package egress

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProxy_EndsDialContextsAfterTheyReturn(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failure"}[failed], func(t *testing.T) {
			f := newProxyFixture(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "upstream is connected")
			}))
			defer server.Close()
			contexts := make(chan context.Context, 2)
			var calls atomic.Int32
			f.proxy.dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
				contexts <- ctx
				if calls.Add(1) == 1 && failed {
					return nil, assert.AnError
				}
				return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, server.Listener.Addr().String())
			}
			client := f.conn(t, testToken)
			reader := bufio.NewReader(client)
			_, err := io.WriteString(client, getRequest("http://first.example/"))
			require.NoError(t, err)
			response, err := http.ReadResponse(reader, nil)
			require.NoError(t, err)
			assert.False(t, response.Close)
			if failed {
				assert.Equal(t, http.StatusBadGateway, response.StatusCode)
				readBody(t, response)
			} else {
				assert.Equal(t, http.StatusOK, response.StatusCode)
				assert.Equal(t, "upstream is connected", readBody(t, response))
			}
			select {
			case ctx := <-contexts:
				select {
				case <-ctx.Done():
				case <-time.After(time.Second):
					t.Error("dial context remained live after the dial returned")
				}
			case <-time.After(time.Second):
				t.Fatal("dial context was not captured")
			}
			_, err = io.WriteString(client, getRequest("http://second.example/"))
			require.NoError(t, err)
			response, err = http.ReadResponse(reader, nil)
			require.NoError(t, err)
			assert.False(t, response.Close)
			assert.Equal(t, http.StatusOK, response.StatusCode)
			assert.Equal(t, "upstream is connected", readBody(t, response))
			assert.EqualValues(t, 2, calls.Load())
		})
	}
}
