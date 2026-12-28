package egress

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProxy_KeysEndWithTheirAgent(t *testing.T) {
	requests := make(chan string, 4)
	ended := make(chan struct{})
	release := make(chan struct{})
	finish := sync.OnceFunc(func() { close(release) })
	t.Cleanup(finish)
	f := newListedFixture(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/wait" {
			requests <- r.Header.Get("Authorization")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = io.WriteString(w, "ready\n")
		if http.NewResponseController(w).Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			close(ended)
		case <-release:
		}
	})
	otherToken := strings.Repeat("b", treeTokenLength)
	otherKeys := f.proxy.NewKeys()
	assert.NotEqual(t, f.keys, otherKeys)
	f.proxy.Open(otherToken, otherKeys)
	neighbor := f.listed(t, otherToken)
	response := listedResponse(t, neighbor, listedGet(f.keys["BOX_VALUE"]))
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	readBody(t, response)
	assert.Equal(t, "Bearer "+f.keys["BOX_VALUE"], <-requests)
	client := f.listed(t, testToken)
	response = listedResponse(t, client, "GET /wait HTTP/1.1\r\nHost: "+listedTestHost+"\r\n\r\n")
	prefix := make([]byte, len("ready\n"))
	_, err := io.ReadFull(response.Body, prefix)
	require.NoError(t, err)
	f.proxy.End(testToken)
	requireClosed(t, client)
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("listed upstream request survived its agent")
	}
	requireClosed(t, f.conn(t, testToken))
	response = listedResponse(t, neighbor, listedGet(otherKeys["BOX_VALUE"]))
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	readBody(t, response)
	assert.Equal(t, "Bearer "+strings.Repeat("sample", 3), <-requests)
}

func TestProxy_StreamsALargeUpload(t *testing.T) {
	const size = 8 << 20
	started := make(chan struct{})
	completed := make(chan int64, 1)
	f := newListedFixture(t, nil, func(w http.ResponseWriter, r *http.Request) {
		prefix := make([]byte, 4096)
		_, err := io.ReadFull(r.Body, prefix)
		if err != nil {
			t.Error(err)
			return
		}
		close(started)
		n, err := io.Copy(io.Discard, r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		completed <- n + int64(len(prefix))
		w.WriteHeader(http.StatusNoContent)
	})
	client := f.listed(t, testToken)
	_, err := fmt.Fprintf(
		client,
		"POST /upload HTTP/1.1\r\nHost: %s\r\nContent-Length: %d\r\nAuthorization: Bearer %s\r\n\r\n%s",
		listedTestHost,
		size,
		f.keys["BOX_VALUE"],
		strings.Repeat("x", 4096),
	)
	require.NoError(t, err)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("host received nothing until the client finished its upload")
	}
	_, err = io.CopyN(client, strings.NewReader(strings.Repeat("x", size-4096)), size-4096)
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(client), nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, response.StatusCode)
	readBody(t, response)
	assert.EqualValues(t, size, <-completed)
}

func TestProxy_EndsListedDialsWithTheirClient(t *testing.T) {
	for _, ending := range []string{"End", "Close", "client_close"} {
		t.Run(ending, func(t *testing.T) {
			f := newListedFixture(t, nil, func(http.ResponseWriter, *http.Request) {})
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
			client := f.listed(t, testToken)
			_, err := io.WriteString(client, listedGet(f.keys["BOX_VALUE"]))
			require.NoError(t, err)
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("listed upstream did not start")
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
				t.Fatal("listed dial outlived its client")
			}
		})
	}
}
