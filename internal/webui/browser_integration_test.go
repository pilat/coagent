//go:build integration

package webui

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const inlineScript = `<script>window.inlineRan = true</script>`

//go:embed testdata/probe.js
var probeScript []byte

type pageReport struct {
	Blocked          []string `json:"blocked"`
	InlineRan        bool     `json:"inline_ran"`
	NavbarWidth      float64  `json:"navbar_width"`
	MainPadding      float64  `json:"main_padding"`
	DialogShown      bool     `json:"dialog_shown"`
	RefusalShown     bool     `json:"refusal_shown"`
	KeptText         string   `json:"kept_text"`
	ConversationFits bool     `json:"conversation_fits"`
}

func TestHandler_TheBuiltClientRunsUnderItsPolicy(t *testing.T) {
	if os.Getenv("COAGENT_WEB_BROWSER_CHECK") == "" {
		t.Skip("needs the built client and a browser; the Web client job sets COAGENT_WEB_BROWSER_CHECK")
	}

	server := httptest.NewServer(probedClient())
	t.Cleanup(server.Close)

	page, err := exec.CommandContext(t.Context(), "google-chrome", "--headless", "--no-sandbox", "--disable-gpu",
		"--user-data-dir="+t.TempDir(), "--window-size=1280,800", "--virtual-time-budget=10000",
		"--dump-dom", server.URL).Output()
	require.NoError(t, err)

	found := regexp.MustCompile(`<pre id="probe">(.*?)</pre>`).FindSubmatch(page)
	require.NotNil(t, found, "the page wrote no report: is the client built? %s", page)

	var report pageReport
	require.NoError(t, json.Unmarshal([]byte(html.UnescapeString(string(found[1]))), &report))
	assert.Equal(t, []string{"script-src-elem inline"}, report.Blocked, "only the inline script added here is blocked")
	assert.False(t, report.InlineRan)
	assert.InDelta(t, 220, report.NavbarWidth, 1)
	assert.Greater(t, report.MainPadding, 220.0)
	assert.True(t, report.DialogShown)
	assert.True(t, report.RefusalShown, "the API answers 503, so the run is refused")
	assert.Equal(t, "keep me", report.KeptText)
	assert.True(t, report.ConversationFits, "the old conversation fills the window and the page does not scroll")
}

// probedClient serves the embedded client with the probe and an inline script added to its page, and no API behind it.
func probedClient() http.Handler {
	client := Handler()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /probe.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write(probeScript)
	})
	mux.HandleFunc("POST /", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	mux.Handle("GET /assets/", client)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		recorder := httptest.NewRecorder()
		client.ServeHTTP(recorder, r)
		w.Header().Set("Content-Type", recorder.Header().Get("Content-Type"))
		w.Header().Set("Content-Security-Policy", recorder.Header().Get("Content-Security-Policy"))
		added := []byte(`<head><script src="/probe.js"></script>` + inlineScript)
		_, _ = w.Write(bytes.Replace(recorder.Body.Bytes(), []byte("<head>"), added, 1))
	})

	return mux
}
