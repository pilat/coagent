package agentclient

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCarrySSH(t *testing.T) {
	for _, test := range []struct{ name, answer, want, problem string }{
		{name: "carried", answer: "HTTP/1.1 200 Connection established\r\n\r\nSSH-2.0-first", want: "SSH-2.0-first, then typed"},
		{name: "refused", answer: "HTTP/1.1 403 Forbidden\r\nContent-Length: 17\r\n\r\ncoagent: refused\n", problem: "coagent: refused"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			defer listener.Close()
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				reader := bufio.NewReader(conn)
				request, err := http.ReadRequest(reader)
				if err != nil || request.URL.String() != "ssh://nas:2222" {
					return
				}
				// One write, so that the client reads the start of the session with the answer.
				_, _ = io.WriteString(conn, test.answer)
				if test.problem == "" {
					typed := make([]byte, 5)
					_, _ = io.ReadFull(reader, typed)
					_, _ = io.WriteString(conn, ", then "+string(typed))
				}
			}()
			input, typing := io.Pipe()
			defer typing.Close()
			go func() { _, _ = io.WriteString(typing, "typed") }()
			var output strings.Builder
			err = CarrySSH(t.Context(), "http://"+listener.Addr().String(), "nas", "2222", input, &output)
			if test.problem != "" {
				require.EqualError(t, err, test.problem)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, output.String())
		})
	}
	require.ErrorContains(t, CarrySSH(t.Context(), "", "nas", "22", nil, nil), "HTTP_PROXY")
}
