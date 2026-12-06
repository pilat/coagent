package webui

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

const (
	// Vite's build.outDir; dist/.gitkeep keeps the embed valid without a build.
	clientDir             = "dist/client"
	contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'; " +
		"font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; " +
		"frame-ancestors 'none'"
	notBuiltNotice = `coagent was built without its web client. Build it with "make web build", then reinstall.`
)

//go:embed all:dist
var dist embed.FS

// Handler serves the embedded web client, or a notice when the binary was built without it.
func Handler() http.Handler {
	client, err := fs.Sub(dist, clientDir)
	if err != nil {
		return http.HandlerFunc(serveNotBuilt)
	}

	return newHandler(client)
}

func newHandler(client fs.FS) http.Handler {
	index, err := fs.ReadFile(client, "index.html")
	if err != nil {
		return http.HandlerFunc(serveNotBuilt)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serveClient(client, index, w, r)
	})
}

func serveClient(client fs.FS, index []byte, w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	asset := strings.HasPrefix(name, "assets/")

	data, err := fs.ReadFile(client, name)
	// A missing script or font must never be answered with the page, least of all an immutable one.
	if err != nil && (asset || path.Ext(name) != "") {
		setHeaders(w.Header(), false)
		http.NotFound(w, r)

		return
	}

	if err != nil {
		name = "index.html"
		data = index
		asset = false
	}

	setHeaders(w.Header(), asset)
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func serveNotBuilt(w http.ResponseWriter, _ *http.Request) {
	setHeaders(w.Header(), false)
	http.Error(w, notBuiltNotice, http.StatusNotFound)
}

func setHeaders(h http.Header, immutable bool) {
	h.Set("Content-Security-Policy", contentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")

	if immutable {
		// Vite names every file under assets/ by its content hash.
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
		return
	}

	h.Set("Cache-Control", "no-cache")
}
