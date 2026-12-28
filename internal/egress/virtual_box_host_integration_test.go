//go:build integration && linux

package egress

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

type virtualGitHost struct {
	server *httptest.Server
	roots  *x509.CertPool
	repo   string
	checks atomic.Int32
}

func newVirtualGitHost(t *testing.T, value string) *virtualGitHost {
	t.Helper()
	base := t.TempDir()
	f := &virtualGitHost{repo: filepath.Join(base, "r.git")}
	virtualGit(t, "init", "--bare", "--quiet", "-b", "main", f.repo)
	virtualGit(t, "--git-dir", f.repo, "config", "http.receivepack", "true")
	ctx := t.Context()
	f.server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		public := strings.HasPrefix(r.URL.Path, "/public/")
		if public {
			r.URL.Path = strings.TrimPrefix(r.URL.Path, "/public")
		}
		_, password, _ := r.BasicAuth()
		if r.URL.Path == "/check" {
			if r.Header.Get("Authorization") != "Bearer "+value && r.Header.Get("Authorization") != "token "+value &&
				password != value {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			f.checks.Add(1)
			_, _ = io.WriteString(w, "accepted")
			return
		}
		if password != value && !public {
			w.Header().Set("WWW-Authenticate", `Basic realm="example"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.ContentLength < 0 {
			if err := spoolVirtualPush(base, r); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			defer r.Body.Close()
		}
		serveVirtualGit(ctx, t, base, w, r)
	}))
	authority, err := newAuthority([]string{"git.example.test"})
	require.NoError(t, err)
	f.server.TLS = &tls.Config{Certificates: []tls.Certificate{authority.leaf}, MinVersion: tls.VersionTLS12}
	f.server.StartTLS()
	t.Cleanup(f.server.Close)
	f.roots = x509.NewCertPool()
	require.True(t, f.roots.AppendCertsFromPEM(authority.certificate))
	return f
}

func serveVirtualGit(ctx context.Context, t *testing.T, base string, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	command := exec.CommandContext(ctx, "git", "http-backend")
	command.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"GIT_PROJECT_ROOT=" + base,
		"GIT_HTTP_EXPORT_ALL=1",
		"REMOTE_USER=x",
		"REMOTE_ADDR=127.0.0.1",
		"REQUEST_METHOD=" + r.Method,
		"PATH_INFO=" + r.URL.Path,
		"QUERY_STRING=" + r.URL.RawQuery,
		"CONTENT_TYPE=" + r.Header.Get("Content-Type"),
		"CONTENT_LENGTH=" + strconv.FormatInt(max(r.ContentLength, 0), 10),
		"HTTP_GIT_PROTOCOL=" + r.Header.Get("Git-Protocol"),
	}
	command.Stdin = r.Body
	// The clone precedes the large push, so backend responses stay small.
	output, err := command.Output()
	require.NoError(t, err)
	reader := bufio.NewReader(bytes.NewReader(output))
	headers, err := textproto.NewReader(reader).ReadMIMEHeader()
	require.NoError(t, err)
	status := http.StatusOK
	if text := headers.Get("Status"); text != "" {
		code, _, _ := strings.Cut(text, " ")
		status, err = strconv.Atoi(code)
		require.NoError(t, err)
		headers.Del("Status")
	}
	maps.Copy(w.Header(), http.Header(headers))
	w.WriteHeader(status)
	_, err = io.Copy(w, reader)
	require.NoError(t, err)
}

func spoolVirtualPush(base string, r *http.Request) error {
	file, err := os.CreateTemp(base, "push-")
	if err != nil {
		return err
	}
	n, err := io.Copy(file, r.Body)
	if err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		_ = file.Close()
		return err
	}
	r.Body, r.ContentLength, r.TransferEncoding = file, n, nil
	return nil
}

func virtualGit(t *testing.T, args ...string) string {
	t.Helper()
	command := exec.CommandContext(t.Context(), "git", args...)
	output, err := command.CombinedOutput()
	require.NoError(t, err, "git %q: %s", args, output)
	return strings.TrimSpace(string(output))
}
