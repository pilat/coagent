//go:build integration

package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
)

// Unlisted calls are refused so a probe declares all the answers its flow depends on.
func probedClient(
	scripts map[string][]byte,
	reports chan<- pageReport,
	pointer http.Handler,
	probe string,
) http.Handler {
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
	for call, answer := range pageAnswers(probe) {
		if responder, ok := answer.(http.HandlerFunc); ok {
			mux.HandleFunc("POST /coagent.v1."+call, responder)
			continue
		}
		mux.HandleFunc("POST /coagent.v1."+call, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(answer)
		})
	}
	registerBrowserBoxAnswers(mux)
	mux.Handle("GET /assets/", client)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		recorder := httptest.NewRecorder()
		client.ServeHTTP(recorder, r)
		w.Header().Set("Content-Type", recorder.Header().Get("Content-Type"))
		w.Header().Set("Content-Security-Policy", recorder.Header().Get("Content-Security-Policy"))
		added := []byte(`<head><script src="/probe.js"></script><script src="/probe_lists.js"></script>` +
			`<script src="/probe_run.js"></script><script src="/probe_pipeline.js"></script><script src="/probe_chat.js"></script>` +
			`<script src="/probe_pipeline_editor.js"></script>` +
			`<script src="/probe_pipeline_handoff.js"></script><script src="/probe_pipeline_runs.js"></script>` +
			`<script src="/probe_run_launch.js"></script><script src="/probe_configuration.js"></script>` + inlineScript)
		_, _ = w.Write(bytes.Replace(recorder.Body.Bytes(), []byte("<head>"), added, 1))
	})

	return mux
}
