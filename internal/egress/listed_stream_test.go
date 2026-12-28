package egress

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestProxy_EndsListedStreamsWithTheirClient(t *testing.T) {
	for _, stage := range []string{"upload", "response"} {
		for _, ending := range []string{"End", "Close", "client_close"} {
			t.Run(stage+"/"+ending, func(t *testing.T) {
				started := make(chan struct{})
				ended := make(chan struct{})
				f := newListedFixture(t, nil, func(w http.ResponseWriter, r *http.Request) {
					defer close(ended)
					if stage == "upload" {
						if _, err := io.CopyN(io.Discard, r.Body, 4096); err != nil {
							return
						}
						close(started)
						_, _ = io.Copy(io.Discard, r.Body)
						return
					}
					_, _ = io.WriteString(w, "ready\n")
					if http.NewResponseController(w).Flush() != nil {
						return
					}
					close(started)
					<-r.Context().Done()
				})
				client := f.listed(t, testToken)
				request := listedGet(f.keys["BOX_VALUE"])
				if stage == "upload" {
					request = "POST / HTTP/1.1\r\nHost: " + listedTestHost + "\r\nContent-Length: 1048576\r\n\r\n" + strings.Repeat(
						"x",
						4096,
					)
				}
				_, err := io.WriteString(client, request)
				require.NoError(t, err)
				select {
				case <-started:
				case <-time.After(time.Second):
					t.Fatal("listed stream did not start")
				}
				switch ending {
				case "End":
					f.proxy.End(testToken)
				case "Close":
					require.NoError(t, f.proxy.Close())
				case "client_close":
					require.NoError(t, client.Close())
				}
				select {
				case <-ended:
				case <-time.After(time.Second):
					t.Fatal("listed stream outlived its client")
				}
			})
		}
	}
}
