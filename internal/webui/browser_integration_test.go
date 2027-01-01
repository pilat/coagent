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
	Titles           map[string]string  `json:"titles"`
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
	assertTabsNameTheirPages(t, report.Titles)
	for address := range report.Pages {
		assert.True(t, report.Interactions["configuration_bar_"+address], "configuration bar missing on %s", address)
	}
	require.NotEmpty(t, report.Interactions)
	for _, name := range []string{
		"search_clear_hit", "search_clear_pointer", "search_cleared", "rename_keeps_fade", "rename_exit_unmounted",
		"runs_covers_cell_bound", "runs_header_no_navigation", "runs_filter_no_navigation", "runs_empty_no_navigation",
		"runs_first_cell_targets_row", "runs_last_cell_targets_row",
		"projects_covers_cell_bound", "projects_header_no_navigation", "projects_filter_no_navigation", "projects_empty_no_navigation",
		"projects_first_cell_targets_row", "projects_last_cell_targets_row",
		"new_run_asks_for_project", "kill_waits_for_answer", "order_held", "held_row_updates", "order_released",
		"project_pick_survives_redraw", "project_enter_closed", "project_edit_notes", "project_edit_missing", "refusal_keeps_place",
		"keyboard_holds_order", "order_released_after_dialog", "menu_count_matches_filter",
		"page_opens_at_top", "back_keeps_place", "tab_is_link", "back_to_pipelines",
		"provider_connection", "provider_used", "models_provider_filter", "model_edit",
		"named_box_shared_home", "named_box_question",
		"pipeline_cards_drawn", "pipeline_lines_drawn", "pipeline_outcome_and_limit", "pipeline_no_attribution",
		"pipeline_editable_title", "pipeline_editable_cards", "pipeline_script_is_text", "pipeline_field_delete_keeps_blocks",
		"pipeline_poll_keeps_picture", "pipeline_added_by_what_follows", "pipeline_poll_keeps_draft",
		"pipeline_saved_whole_document", "pipeline_save_clears_undo", "pipeline_save_refreshes_used_by",
		"pipeline_save_releases_leave_guard", "scoped_pipeline_saved", "scoped_pipeline_save_releases_leave_guard",
		"scoped_pipeline_removed", "scoped_pipeline_remove_refreshes_list",
		"pipeline_new_uses_keyboard", "pipeline_new_save_once", "pipeline_new_save_releases_guard",
		"pipeline_leave_asks_once", "pipeline_stay_keeps_draft", "pipeline_stay_keeps_history",
		"pipeline_leaves_by_back", "pipeline_leaves_by_link", "pipeline_escape_closes_list_first", "pipeline_add_cancel_returns_focus",
		"pipeline_insert_cancel_returns_focus", "pipeline_editor_remove_releases_guard", "pipeline_editor_remove_refreshes_list",
		"pipeline_delete_closes_panel", "pipeline_delete_focuses_without_selecting", "pipeline_delete_twice_removes_one",
		"pipeline_image_button_shape", "pipeline_remove_in_header", "pipeline_undo_keeps_earlier_typing",
		"pipeline_labels_above_lines", "pipeline_opens_in_place", "pipeline_labels_add_no_tab_stop", "pipeline_label_selects_connection",
		"scoped_pipeline_drawn", "global_pipelines_keep_scope",
		"pipeline_replacement_panel_keeps_focus", "scoped_pipeline_creation_has_no_gap",
		"scoped_pipeline_creation_keeps_edits", "pipeline_label_delete_removes_connection", "pipeline_start_settings_saved",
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
	scripts := make(map[string][]byte)
	for _, name := range []string{
		"probe.js", "probe_lists.js", "probe_run.js", "probe_pipeline.js",
		"probe_pipeline_editor.js", "probe_pipeline_handoff.js",
	} {
		script, err := os.ReadFile("testdata/" + name)
		require.NoError(t, err)
		scripts[name] = script
	}
	reports := make(chan pageReport, 1)
	browser := exec.CommandContext(t.Context(), "google-chrome", "--headless", "--no-sandbox", "--disable-gpu",
		"--user-data-dir="+t.TempDir(), fmt.Sprintf("--window-size=%d,800", width))
	server := httptest.NewServer(probedClient(scripts, reports, attachPointer(t, browser)))
	t.Cleanup(server.Close)
	browser.Args = append(browser.Args, server.URL)

	var stderr bytes.Buffer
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
	case <-time.After(120 * time.Second):
		failure = "browser sent no probe report within 120s"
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
		"#/projects":                             {"shop", "/work/shop"},
		"#/projects/%2Fwork%2Fshop":              {"/work/shop", "Check", "Running"},
		"#/projects/%2Fwork%2Fshop/pipelines":    {"Checked change", "Pipelines"},
		"#/projects/%2Fwork%2Fshop/pipelines/17": {"Checked change", "Implement", "Lint", "Push", "Fix"},
		"#/projects/%2Fwork%2Fshop/environment":  {"Running", "image:old"},
		"#/projects/%2Fwork%2Fgone/pipelines":    {"gone", "Unlisted pipeline"},
		"#/projects/%2Fwork%2Fgone/pipelines/18": {"Unlisted pipeline", "Inspect"},
		"#/pipelines":                            {"Checked change", "shop"},
		"#/runs":                                 {"Check"},
		"#/runs/7":                               {"Check", "a-wide-column", "Conversation"},
		"#/runs/7/process/server-1":              {"Check", "Conversation", "server-1"},
		"#/environments":                         {"image:new", "shop", "Running", "image:old", "gone", "Stopped"},
		"#/secrets":                              {"FORGE", "example.com"},
		"#/providers":                            {"main", "MODEL_KEY", "1 model"},
		"#/models":                               {"main/Test model", "vendor/model", "Default"},
	} {
		for _, text := range texts {
			assert.Contains(t, pages[address], text, address)
		}
	}
}

func assertTabsNameTheirPages(t *testing.T, titles map[string]string) {
	t.Helper()
	pages := []struct{ address, title string }{
		{"#/projects", "Projects · coagent"},
		{"#/projects/%2Fwork%2Fshop", "shop · coagent"},
		{"#/projects/%2Fwork%2Fshop/pipelines", "shop · coagent"},
		{"#/projects/%2Fwork%2Fshop/pipelines/17", "Checked change · coagent"},
		{"#/projects/%2Fwork%2Fshop/environment", "shop · coagent"},
		{"#/projects/%2Fwork%2Fgone/pipelines", "gone · coagent"},
		{"#/projects/%2Fwork%2Fgone/pipelines/18", "Unlisted pipeline · coagent"},
		{"#/pipelines", "Pipelines · coagent"},
		{"#/runs", "Runs · coagent"},
		{"#/runs/7", "Check · shop"},
		{"#/runs/7/process/server-1", "Check · shop"},
		{"#/environments", "Environments · coagent"},
		{"#/secrets", "Secrets · coagent"},
		{"#/providers", "Providers · coagent"},
		{"#/models", "Models · coagent"},
	}
	want := make(map[string]string, len(pages))
	for _, page := range pages {
		want[page.address] = page.title
	}
	assert.Equal(t, want, titles)
}

// Creation stays refused, so the New run form must keep its draft.
func probedClient(scripts map[string][]byte, reports chan<- pageReport, pointer http.Handler) http.Handler {
	client := Handler()
	mux := http.NewServeMux()
	for name, script := range scripts {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = w.Write(script)
		})
	}
	mux.Handle("POST /probe-pointer", pointer)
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
		if responder, ok := answer.(http.HandlerFunc); ok {
			mux.HandleFunc("POST /coagent.v1."+call, responder)
			continue
		}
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
		added := []byte(`<head><script src="/probe.js"></script><script src="/probe_lists.js"></script>` +
			`<script src="/probe_run.js"></script><script src="/probe_pipeline.js"></script>` +
			`<script src="/probe_pipeline_editor.js"></script>` +
			`<script src="/probe_pipeline_handoff.js"></script>` + inlineScript)
		_, _ = w.Write(bytes.Replace(recorder.Body.Bytes(), []byte("<head>"), added, 1))
	})

	return mux
}
