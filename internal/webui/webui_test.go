package webui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testIndex  = `<!doctype html><script type="module" src="/assets/app-abc.js"></script>`
	testScript = "console.log(1)"
	immutable  = "public, max-age=31536000, immutable"
	wantPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; " +
		"connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
)

func TestHandler_ServesTheBuiltClient(t *testing.T) {
	t.Parallel()
	handler := newHandler(fstest.MapFS{
		"index.html":        {Data: []byte(testIndex)},
		"assets/app-abc.js": {Data: []byte(testScript)},
	})
	for _, tc := range []struct {
		name, method, path, contentType, body, cache string
		status                                       int
	}{
		{
			name: "root", path: "/", status: http.StatusOK,
			contentType: "text/html", body: testIndex, cache: "no-cache",
		},
		{
			name: "index by name", path: "/index.html", status: http.StatusOK,
			contentType: "text/html", body: testIndex, cache: "no-cache",
		},
		{
			name: "hashed asset", path: "/assets/app-abc.js", status: http.StatusOK,
			contentType: "javascript", body: testScript, cache: immutable,
		},
		{
			name: "missing asset", path: "/assets/missing.js", status: http.StatusNotFound,
			contentType: "text/plain", body: "404 page not found\n", cache: "no-cache",
		},
		{
			name: "missing file with an extension", path: "/favicon.ico", status: http.StatusNotFound,
			contentType: "text/plain", body: "404 page not found\n", cache: "no-cache",
		},
		{
			name: "extensionless route", path: "/some/route", status: http.StatusOK,
			contentType: "text/html", body: testIndex, cache: "no-cache",
		},
		{
			name: "traversal stays inside the client", path: "/../../webui.go", status: http.StatusNotFound,
			contentType: "text/plain", body: "404 page not found\n", cache: "no-cache",
		},
		{
			name: "head", method: http.MethodHead, path: "/", status: http.StatusOK,
			contentType: "text/html", body: "", cache: "no-cache",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			method := tc.method
			if method == "" {
				method = http.MethodGet
			}
			response := serve(t, handler, method, tc.path)
			assert.Equal(t, tc.status, response.StatusCode)
			assert.Contains(t, response.Header.Get("Content-Type"), tc.contentType)
			assert.Equal(t, tc.cache, response.Header.Get("Cache-Control"))
			assertSecurityHeaders(t, response.Header)
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			assert.Equal(t, tc.body, string(body))
		})
	}
}

func TestHandler_AnswersEveryRequestWithANoticeWhenNotBuilt(t *testing.T) {
	t.Parallel()
	handler := newHandler(fstest.MapFS{})
	for _, path := range []string{"/", "/assets/app-abc.js", "/some/route"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			response := serve(t, handler, http.MethodGet, path)
			assert.Equal(t, http.StatusNotFound, response.StatusCode)
			assert.Equal(t, "text/plain; charset=utf-8", response.Header.Get("Content-Type"))
			assert.Equal(t, "no-cache", response.Header.Get("Cache-Control"))
			assertSecurityHeaders(t, response.Header)
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			assert.Contains(t, string(body), "built without its web client")
		})
	}
}

func TestHandler_TheEmbeddedClientCarriesThePolicy(t *testing.T) {
	t.Parallel()
	response := serve(t, Handler(), http.MethodGet, "/")
	assertSecurityHeaders(t, response.Header)
}

func serve(t *testing.T, handler http.Handler, method, path string) *http.Response {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), method, path, nil))
	response := recorder.Result()
	t.Cleanup(func() { _ = response.Body.Close() })

	return response
}

func assertSecurityHeaders(t *testing.T, header http.Header) {
	t.Helper()
	assert.Equal(t, wantPolicy, header.Get("Content-Security-Policy"))
	assert.Equal(t, "nosniff", header.Get("X-Content-Type-Options"))
	assert.Equal(t, "no-referrer", header.Get("Referrer-Policy"))
}
