//go:build integration

package webui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const inlineScript = `<script>window.inlineRan = true</script>`

type pageReport struct {
	Error            string             `json:"error"`
	Step             string             `json:"step"`
	Blocked          []string           `json:"blocked"`
	InlineRan        bool               `json:"inline_ran"`
	NavbarWidth      float64            `json:"navbar_width"`
	MainPadding      float64            `json:"main_padding"`
	DialogShown      bool               `json:"dialog_shown"`
	RefusalShown     bool               `json:"refusal_shown"`
	KeptText         string             `json:"kept_text"`
	LogScrolls       bool               `json:"log_scrolls"`
	LogFits          bool               `json:"log_fits"`
	SidesMoved       map[string]float64 `json:"sides_moved"`
	PlaceMoved       map[string]float64 `json:"place_moved"`
	RowMoved         map[string]float64 `json:"row_moved"`
	EscapeShowsRow   bool               `json:"escape_shows_row"`
	AddressOpensFold bool               `json:"address_opens_fold"`
	Images           int                `json:"images"`
	ConversationFits bool               `json:"conversation_fits"`
	Fonts            []string           `json:"fonts"`
	Pages            map[string]string  `json:"pages"`
	Interactions     map[string]bool    `json:"interactions"`
	Cursors          map[string]string  `json:"cursors"`
}

func TestHandler_TheBuiltClientRunsUnderItsPolicy(t *testing.T) {
	if os.Getenv("COAGENT_WEB_BROWSER_CHECK") == "" {
		t.Skip("needs the built client and a browser; the Web client job sets COAGENT_WEB_BROWSER_CHECK")
	}

	for _, width := range []int{1440, 1024} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			assertRunsUnderItsPolicy(t, readBrowserReport(t, width))
		})
	}
}

func assertRunsUnderItsPolicy(t *testing.T, report pageReport) {
	t.Helper()

	require.Empty(t, report.Error, "probe failed at %s; partial report: %+v", report.Step, report)
	t.Logf("sides_moved=%v place_moved=%v row_moved=%v escape_shows_row=%t address_opens_fold=%t",
		report.SidesMoved, report.PlaceMoved, report.RowMoved, report.EscapeShowsRow, report.AddressOpensFold)
	t.Logf("cursors=%v", report.Cursors)
	assert.Equal(t, map[string]string{
		"shell_menu": "pointer", "row_link": "pointer", "row_overlay": "pointer",
		"sort_title": "pointer", "disabled_control": "default",
	}, report.Cursors)
	assert.Equal(t, []string{"script-src-elem inline"}, report.Blocked, "only the inline script added here is blocked")
	assert.False(t, report.InlineRan)
	assert.InDelta(t, 220, report.NavbarWidth, 1)
	assert.Greater(t, report.MainPadding, 220.0)
	assert.True(t, report.DialogShown)
	assert.True(t, report.RefusalShown, "the API answers 503 to a new run, so it is refused")
	assert.Equal(t, "keep me", report.KeptText)
	assert.True(t, report.LogScrolls, "the log scrolls inside the window")
	assert.True(t, report.LogFits, "a wide table scrolls by itself and nothing is wider than the log")
	assertNothingMoves(t, report)
	assert.True(t, report.EscapeShowsRow, "Escape closes a call out of view and returns to its row")
	assert.True(t, report.AddressOpensFold, "a call's address opens the fold that was closed over it")
	assert.Zero(t, report.Images)
	assert.Contains(t, report.Fonts, "Geist Variable", "the self-hosted text font loads under the policy")
	assert.Contains(t, report.Fonts, "Geist Mono Variable", "the self-hosted mono font loads under the policy")
	assert.True(t, report.ConversationFits, "the message box is in view and the page does not scroll")
	assertPagesShowTheAnswers(t, report.Pages)
	require.NotEmpty(t, report.Interactions)
	for _, name := range []string{
		"search_clear_hit", "search_clear_pointer", "search_cleared", "rename_keeps_fade", "rename_exit_unmounted",
		"runs_covers_cell_bound", "runs_header_no_navigation", "runs_filter_no_navigation", "runs_empty_no_navigation",
		"runs_first_cell_targets_row", "runs_last_cell_targets_row",
		"projects_covers_cell_bound", "projects_header_no_navigation", "projects_filter_no_navigation", "projects_empty_no_navigation",
		"projects_first_cell_targets_row", "projects_last_cell_targets_row",
	} {
		assert.Contains(t, report.Interactions, name)
	}
	for name, passed := range report.Interactions {
		assert.True(t, passed, name)
	}
}

func assertNothingMoves(t *testing.T, report pageReport) {
	t.Helper()

	for _, opened := range []string{"call", "subagent", "nested", "process", "conversation"} {
		require.Contains(t, report.SidesMoved, opened)
		assert.Zero(t, report.SidesMoved[opened], "opening a %s moves the tree or the right side", opened)
	}
	for _, call := range []string{"closed", "opened"} {
		require.Contains(t, report.PlaceMoved, call)
		assert.Less(t, report.PlaceMoved[call], 3.0, "a call %s above the view moves what is read", call)
		require.Contains(t, report.RowMoved, call)
		assert.Less(t, report.RowMoved[call], 0.5, "a call %s at the top edge moves its row", call)
	}
}

func readBrowserReport(t *testing.T, width int) pageReport {
	t.Helper()
	script, err := os.ReadFile("testdata/probe.js")
	require.NoError(t, err)
	reports := make(chan pageReport, 1)
	server := httptest.NewServer(probedClient(script, reports))
	t.Cleanup(server.Close)

	var stderr bytes.Buffer
	browser := exec.CommandContext(t.Context(), "google-chrome", "--headless", "--no-sandbox", "--disable-gpu",
		"--user-data-dir="+t.TempDir(), fmt.Sprintf("--window-size=%d,800", width), server.URL)
	browser.Stderr = &stderr
	browser.WaitDelay = 5 * time.Second
	require.NoError(t, browser.Start())
	done := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = browser.Wait()
		close(done)
	}()

	var report pageReport
	var failure string
	select {
	case report = <-reports:
	case <-done:
		failure = "browser exited before sending its report"
	case <-time.After(60 * time.Second):
		failure = "browser sent no probe report within 60s"
	}

	_ = browser.Process.Signal(os.Interrupt)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = browser.Process.Kill()
		<-done
	}

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("browser stderr:\n%s", stderr.String())
		}
	})
	require.Empty(t, failure, "%s (browser exit: %v)", failure, waitErr)

	return report
}

func assertPagesShowTheAnswers(t *testing.T, pages map[string]string) {
	t.Helper()
	for address, texts := range map[string][]string{
		"#/projects":                            {"shop", "/work/shop"},
		"#/projects/%2Fwork%2Fshop":             {"/work/shop", "Check", "Running"},
		"#/projects/%2Fwork%2Fshop/pipeline":    {"starts with the run", "default model vendor/model"},
		"#/projects/%2Fwork%2Fshop/environment": {"Running", "image:old"},
		"#/runs":                                {"Check"},
		"#/runs/7":                              {"Check", "a-wide-column", "Conversation"},
		"#/runs/7/process/server-1":             {"Check", "Conversation", "server-1"},
		"#/pipelines":                           {"shop", "starts with the run", "default model vendor/model"},
		"#/environments":                        {"image:new", "shop", "Running", "image:old", "gone", "Stopped"},
		"#/secrets":                             {"FORGE", "example.com"},
	} {
		for _, text := range texts {
			assert.Contains(t, pages[address], text, address)
		}
	}
}

// Scrolling checks need repeatable long answers without a running daemon.
func pageAnswers() map[string]any {
	row := strings.Repeat("| a-wide-column ", 30) + "|\n"
	answer := row + strings.Repeat("| --- ", 30) + "|\n" + row +
		"\n```go\n" + strings.Repeat("code ", 200) + "\n```\n\n" +
		strings.Repeat("w", 300) + "\n\n![A picture](https://example.com/picture.png)\n\n"
	block := map[string]any{
		"kind": "BLOCK_KIND_AI", "startCondition": "START_CONDITION_RUN_STARTED", "model": "vendor/model",
	}
	project := map[string]any{
		"name": "shop", "workDir": "/work/shop", "pipeline": map[string]any{"blocks": []any{block}},
	}
	boxes := []any{
		map[string]any{"workDir": "/work/shop", "projectName": "shop", "image": "image:old", "running": true},
		map[string]any{"workDir": "/work/gone", "projectName": "gone", "image": "image:old"},
	}
	secret := map[string]any{"name": "FORGE", "hosts": []any{"example.com"}}
	run := map[string]any{
		"id":             "7",
		"projectWorkDir": "/work/shop",
		"projectName":    "shop",
		"model":          "vendor/model",
		"title":          "Check",
		"state":          "RUNTIME_STATE_IDLE",
		"turnOver":       true,
	}
	other := map[string]any{
		"id": "8", "projectWorkDir": "/work/shop", "projectName": "shop", "title": "Other run",
		"state": "RUNTIME_STATE_IDLE", "turnOver": true,
	}
	third := map[string]any{
		"id": "9", "projectWorkDir": "/work/notes", "projectName": "notes", "title": "Third run",
		"state": "RUNTIME_STATE_IDLE", "turnOver": true,
	}
	notes := map[string]any{"name": "notes", "workDir": "/work/notes"}
	encoded := map[string]any{"name": "Encoded folder", "workDir": "/work/100% #проект"}

	call := map[string]any{"id": "x", "name": "Read", "argument": "main.go", "state": "TOOL_CALL_STATE_COMPLETED"}
	rows := []any{map[string]any{
		"id": "1", "sessionId": "7", "type": "OUTPUT_TYPE_MESSAGE", "kind": "OUTPUT_KIND_STEP",
		"createdAt": "2026-12-28T10:00:00Z", "toolCalls": []any{call},
	}}
	for id := 2; id <= 11; id++ {
		rows = append(rows, map[string]any{
			"id": strconv.Itoa(id), "sessionId": "7", "type": "OUTPUT_TYPE_MESSAGE", "kind": "OUTPUT_KIND_ANSWER",
			"createdAt": "2026-12-28T10:00:00Z", "content": answer,
		})
	}

	return map[string]any{
		"DiscoveryService/ListProjects":     map[string]any{"projects": []any{project, notes, encoded}},
		"DiscoveryService/ListBoxes":        map[string]any{"boxes": boxes, "newBoxImage": "image:new"},
		"DiscoveryService/ListSecrets":      map[string]any{"secrets": []any{secret}},
		"SessionService/ListSessions":       map[string]any{"sessions": []any{run, other, third}},
		"SessionService/ListSessionDetails": map[string]any{},
		"SessionService/SetSessionTitle":    map[string]any{},
		"SessionService/KillSession":        map[string]any{},
		"SessionService/ListInputs":         map[string]any{},
		"SessionService/GetToolCall": map[string]any{
			"toolCall": call, "arguments": `{"path":"main.go"}`, "result": strings.Repeat("line\n", 100),
		},
		"SessionService/ListSubagents": map[string]any{"subagents": []any{
			map[string]any{"sessionId": "8", "parentId": "7", "depth": 1, "description": "inspect"},
			map[string]any{"sessionId": "9", "parentId": "8", "depth": 2, "description": "nested"},
		}},
		"SessionService/ListSubagentMessages": map[string]any{},
		"SessionService/ListBackgroundProcesses": map[string]any{"processes": []any{
			map[string]any{"id": "server-1", "state": "running"},
		}},
		"SessionService/GetBackgroundProcessOutput": map[string]any{"output": "cmVhZHkK"},
		"OutputService/ListOutput":                  map[string]any{"rows": rows},
	}
}

// Creation stays refused, so the New run form must keep its draft.
func probedClient(script []byte, reports chan<- pageReport) http.Handler {
	client := Handler()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /probe.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write(script)
	})
	mux.HandleFunc("POST /probe-report", func(w http.ResponseWriter, r *http.Request) {
		var report pageReport
		if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
			report.Error = "decode probe report: " + err.Error()
		}
		reports <- report
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	for call, answer := range pageAnswers() {
		mux.HandleFunc("POST /coagent.v1."+call, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(answer)
		})
	}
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
