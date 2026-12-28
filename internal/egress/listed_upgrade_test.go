package egress

import (
	"bufio"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProxy_UpgradesAListedWebSocketWithAuthorization(t *testing.T) {
	auth := make(chan string, 1)
	f := newListedFixture(t, nil, func(w http.ResponseWriter, r *http.Request) {
		auth <- r.Header.Get("Authorization")
		conn, _, err := http.NewResponseController(w).Hijack()
		if !assert.NoError(t, err) {
			return
		}
		defer conn.Close()
		_, err = io.WriteString(
			conn,
			"HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n",
		)
		if !assert.NoError(t, err) {
			return
		}
		frame := make([]byte, 8)
		_, err = io.ReadFull(conn, frame)
		if !assert.NoError(t, err) {
			return
		}
		assert.Equal(t, []byte{0x81, 0x82, 1, 2, 3, 4, 'h' ^ 1, 'i' ^ 2}, frame)
		_, err = conn.Write([]byte{0x81, 2, 'h', 'i'})
		assert.NoError(t, err)
	})
	client := f.listed(t, testToken)
	_, err := io.WriteString(client, "GET / HTTP/1.1\r\nHost: "+listedTestHost+
		"\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nAuthorization: Bearer "+f.keys["BOX_VALUE"]+"\r\n\r\n")
	require.NoError(t, err)
	reader := bufio.NewReader(client)
	response, err := http.ReadResponse(reader, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })
	require.Equal(t, http.StatusSwitchingProtocols, response.StatusCode)
	assert.Equal(t, "websocket", response.Header.Get("Upgrade"))
	assert.Equal(t, "Bearer "+strings.Repeat("sample", 3), <-auth)
	_, err = client.Write([]byte{0x81, 0x82, 1, 2, 3, 4, 'h' ^ 1, 'i' ^ 2})
	require.NoError(t, err)
	frame := make([]byte, 4)
	_, err = io.ReadFull(reader, frame)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x81, 2, 'h', 'i'}, frame)
}
