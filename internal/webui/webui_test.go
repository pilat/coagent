package webui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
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

func TestHandler_ThePageCarriesAFreshStyleNonce(t *testing.T) {
	t.Parallel()
	index := `<meta content="COAGENT_STYLE_NONCE"><style nonce="COAGENT_STYLE_NONCE"></style>`
	handler := newHandler(fstest.MapFS{"index.html": {Data: []byte(index)}})
	nonces := make(map[string]bool)
	for _, path := range []string{"/", "/index.html", "/some/route", "/"} {
		response := serve(t, handler, http.MethodGet, path)
		policy := response.Header.Get("Content-Security-Policy")
		match := regexp.MustCompile(` 'nonce-([^']+)'`).FindStringSubmatch(policy)
		require.Len(t, match, 2)
		nonce := match[1]
		assert.Len(t, nonce, 26)
		assert.False(t, nonces[nonce])
		nonces[nonce] = true
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		assert.Equal(t, 2, strings.Count(string(body), nonce))
		assert.NotContains(t, string(body), "COAGENT_STYLE_NONCE")
		assert.Contains(t, policy, "; script-src 'self';")
		assertSecurityHeaders(t, response.Header)
	}
}

func TestHandler_ThePageIsAlwaysWhole(t *testing.T) {
	t.Parallel()
	index := `<!doctype html><meta nonce="COAGENT_STYLE_NONCE">`
	handler := newHandler(fstest.MapFS{"index.html": {Data: []byte(index)}})
	for _, tc := range []struct {
		name, header, value string
	}{
		{name: "entity tag", header: "If-None-Match", value: "*"},
		{name: "modified time", header: "If-Modified-Since", value: "Mon, 02 Jan 2006 15:04:05 GMT"},
		{name: "range", header: "Range", value: "bytes=0-3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			request.Header.Set(tc.header, tc.value)
			handler.ServeHTTP(recorder, request)
			assert.Equal(t, http.StatusOK, recorder.Code)
			assert.Equal(t, "text/html; charset=utf-8", recorder.Header().Get("Content-Type"))
			match := regexp.MustCompile(` 'nonce-([^']+)'`).
				FindStringSubmatch(recorder.Header().Get("Content-Security-Policy"))
			require.Len(t, match, 2)
			assert.Equal(t, strings.ReplaceAll(index, "COAGENT_STYLE_NONCE", match[1]), recorder.Body.String())
			assertSecurityHeaders(t, recorder.Header())
		})
	}
}

func TestHandler_OnlyThePageCarriesANonce(t *testing.T) {
	t.Parallel()
	client := newHandler(fstest.MapFS{
		"index.html":    {Data: []byte(testIndex)},
		"assets/app.js": {Data: []byte(testScript)},
	})
	for _, tc := range []struct {
		name    string
		handler http.Handler
		path    string
	}{
		{name: "asset", handler: client, path: "/assets/app.js"},
		{name: "missing asset", handler: client, path: "/assets/missing.js"},
		{name: "not built", handler: newHandler(fstest.MapFS{}), path: "/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			response := serve(t, tc.handler, http.MethodGet, tc.path)
			assert.Equal(t, wantPolicy, response.Header.Get("Content-Security-Policy"))
		})
	}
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
	policy := header.Get("Content-Security-Policy")
	nonce := regexp.MustCompile(` 'nonce-[^']+'`).FindString(policy)
	policy = strings.Replace(policy, nonce, "", 1)
	assert.Equal(t, wantPolicy, policy)
	assert.Equal(t, "nosniff", header.Get("X-Content-Type-Options"))
	assert.Equal(t, "no-referrer", header.Get("Referrer-Policy"))
}
