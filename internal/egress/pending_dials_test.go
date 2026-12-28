package egress

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestProxy_EndsPendingDialsWithTheirClient(t *testing.T) {
	for _, protocol := range []string{"plain", "CONNECT"} {
		for _, ending := range []string{"End", "client_close"} {
			t.Run(protocol+"/"+ending, func(t *testing.T) {
				f := newProxyFixture(t)
				started := make(chan struct{})
				ended := make(chan struct{})
				release := make(chan struct{})
				t.Cleanup(func() { close(release) })
				f.proxy.dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
					close(started)
					select {
					case <-ctx.Done():
						close(ended)
						return nil, ctx.Err()
					case <-release:
						return nil, context.Canceled
					}
				}
				client := f.conn(t, testToken)
				request := getRequest("http://public.example/")
				if protocol == "CONNECT" {
					request = "CONNECT public.example:443 HTTP/1.1\r\nHost: public.example:443\r\n\r\n"
				}
				_, err := io.WriteString(client, request)
				require.NoError(t, err)
				select {
				case <-started:
				case <-time.After(time.Second):
					t.Fatal("upstream dial did not start")
				}
				if ending == "End" {
					f.proxy.End(testToken)
				} else {
					require.NoError(t, client.Close())
				}
				select {
				case <-ended:
				case <-time.After(time.Second):
					t.Fatal("pending dial outlived its client connection")
				}
			})
		}
	}
}
