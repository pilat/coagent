package egress

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const listedTestHost = "git.example.test"

type listedFixture struct {
	*proxyFixture
	server *httptest.Server
	issuer *authority
	keys   map[string]string
}

func newListedFixture(t *testing.T, secrets []Secret, handler http.HandlerFunc) *listedFixture {
	t.Helper()
	if secrets == nil {
		secrets = []Secret{{Name: "BOX_VALUE", Value: strings.Repeat("sample", 3), Hosts: []string{listedTestHost}}}
	}
	f := &listedFixture{proxyFixture: newSecretProxyFixture(t, secrets)}
	issuer, err := newAuthority([]string{listedTestHost, "api.example.test", "unlisted.example.com"})
	require.NoError(t, err)
	f.issuer = issuer
	f.server = httptest.NewUnstartedServer(handler)
	f.server.TLS = &tls.Config{Certificates: []tls.Certificate{issuer.leaf}, MinVersion: tls.VersionTLS12}
	f.server.StartTLS()
	t.Cleanup(f.server.Close)
	f.route(f.server.Listener.Addr().String())
	f.proxy.transport.TLSClientConfig = &tls.Config{
		RootCAs:    listedRoots(t, issuer.certificate),
		MinVersion: tls.VersionTLS12,
	}
	f.keys = f.proxy.NewKeys()
	f.proxy.Open(testToken, f.keys)
	return f
}

func listedRoots(t *testing.T, certificate []byte) *x509.CertPool {
	t.Helper()
	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM(certificate))
	return roots
}

func (f *listedFixture) secure(t *testing.T, token, host, port string, certificate []byte) *tls.Conn {
	t.Helper()
	conn := f.conn(t, token)
	_, err := fmt.Fprintf(conn, "CONNECT %s:%s HTTP/1.1\r\nHost: %s:%s\r\n\r\n", host, port, host, port)
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	secure := tls.Client(
		conn,
		&tls.Config{RootCAs: listedRoots(t, certificate), ServerName: host, MinVersion: tls.VersionTLS12},
	)
	require.NoError(t, secure.HandshakeContext(t.Context()))
	t.Cleanup(func() { _ = secure.Close() })
	return secure
}

func (f *listedFixture) listed(t *testing.T, token string) *tls.Conn {
	t.Helper()
	return f.secure(t, token, listedTestHost, httpsPort, f.proxy.authority.certificate)
}

func listedResponse(t *testing.T, conn io.ReadWriter, raw string) *http.Response {
	t.Helper()
	_, err := io.WriteString(conn, raw)
	require.NoError(t, err)
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func listedGet(key string) string {
	return "GET / HTTP/1.1\r\nHost: " + listedTestHost + "\r\nAuthorization: Bearer " + key + "\r\n\r\n"
}

func newPlainListedServer(t *testing.T, requests chan<- *http.Request) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Clone(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	return server
}
