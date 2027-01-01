//go:build integration

package webui

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkPipelineRunsUnderPolicy(t *testing.T) {
	for _, width := range []int{1440, 1200, 1024} {
		t.Run("pipeline runs/"+strconv.Itoa(width), func(t *testing.T) {
			report := readBrowserReport(t, width, "pipeline-runs")
			require.Empty(t, report.Error, "probe failed at %s; partial report: %+v", report.Step, report)
			assert.Equal(t, "complete", report.Step)
			assert.Equal(t, []string{"script-src-elem inline"}, report.Blocked)
			assert.GreaterOrEqual(t, len(report.Interactions), 10)
			for name, passed := range report.Interactions {
				assert.True(t, passed, name)
			}
		})
	}
}

func browserRunAnswers(pipelines *browserPipelines, live []any) map[string]any {
	var mu sync.Mutex
	continued := false
	starts := make(map[string]string)
	launched := make(map[string]map[string]any)
	snapshots := make(map[string]map[string]any)
	inputs := make(map[string]json.RawMessage)
	past := acceptancePipeline()
	if image := pipelines.documents["17"]["image"]; image != nil {
		past["image"] = image
	}
	past["inputs"] = append(past["inputs"].([]any), map[string]any{"name": "base"})
	answer := func(f func(map[string]string) map[string]any) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var body map[string]json.RawMessage
			_ = json.NewDecoder(r.Body).Decode(&body)
			fields := make(map[string]string, len(body))
			for name, value := range body {
				var field string
				if json.Unmarshal(value, &field) == nil {
					fields[name] = field
				} else if name == "inputs" {
					fields[name] = string(value)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			got := f(fields)
			w.Header().Set("Content-Type", "application/json")
			switch got["code"] {
			case "failed_precondition":
				w.WriteHeader(http.StatusBadRequest)
			case "unavailable":
				w.WriteHeader(http.StatusServiceUnavailable)
			}
			_ = json.NewEncoder(w).Encode(got)
		}
	}
	runs := func() []map[string]any {
		second := browserRun("202", "FAILED")
		if continued {
			second = browserRun("202", "RUNNING")
		}
		current := []map[string]any{second, browserRun("201", "RUNNING"), browserRun("200", "SUCCEEDED")}
		for offset := range len(launched) {
			current = append([]map[string]any{launched[strconv.Itoa(203+2*offset)]}, current...)
		}
		for _, run := range current {
			if run["image"] == nil {
				run["image"] = past["image"]
			}
		}
		return current
	}
	return map[string]any{
		"PipelineService/ListRuns": answer(func(fields map[string]string) map[string]any {
			listed := make([]map[string]any, 0)
			for _, run := range runs() {
				if (fields["workDir"] == "" || fields["workDir"] == run["workDir"]) &&
					(fields["state"] == "" || fields["state"] == run["state"]) {
					listed = append(listed, run)
				}
			}
			return map[string]any{"runs": listed}
		}),
		"PipelineService/GetRun": answer(func(fields map[string]string) map[string]any {
			id := fields["runId"]
			if id == "299" {
				return map[string]any{"code": "unavailable", "message": "Read interrupted"}
			}
			if id == "199" {
				return browserLongCommandRun(past["image"])
			}
			for _, run := range runs() {
				if id == run["id"] {
					var given any = map[string]string{"task": "the first line\nand the second", "base": ""}
					pipeline := past
					if snapshot := snapshots[id]; snapshot != nil {
						pipeline, given = snapshot, inputs[id]
					}
					return map[string]any{
						"run":        run,
						"pipeline":   pipeline,
						"inputs":     given,
						"executions": browserExecutions(run),
					}
				}
			}
			return map[string]any{"code": "failed_precondition", "message": "No such run"}
		}),
		"PipelineService/StartRun": answer(func(fields map[string]string) map[string]any {
			key := fields["idempotencyKey"]
			if id := starts[key]; id != "" {
				return map[string]any{"runId": id}
			}
			pipelines.mu.Lock()
			pipeline := pipelines.documents[fields["pipelineId"]]
			pipelines.mu.Unlock()
			if pipeline == nil {
				return map[string]any{"code": "failed_precondition", "message": "No such pipeline"}
			}
			id := strconv.Itoa(203 + 2*len(launched))
			run := browserRun(id, "RUNNING")
			run["title"] = browserInputTitle(pipeline, fields["inputs"])
			run["image"], run["pipelineName"], run["pipelineId"] = pipeline["image"], pipeline["name"], pipeline["id"]
			starts[key], launched[id], snapshots[id], inputs[id] = id, run, pipeline, json.RawMessage(fields["inputs"])
			return map[string]any{"runId": id}
		}),
		"PipelineService/RunAgain": answer(func(_ map[string]string) map[string]any {
			continued = true
			return map[string]any{}
		}),
		"PipelineService/StopRun": answer(func(fields map[string]string) map[string]any {
			if run := launched[fields["runId"]]; run != nil {
				run["state"], run["endedAt"] = "RUN_STATE_STOPPED", "2026-12-29T02:03:00Z"
				run["executions"] = browserExecutions(run)
				return map[string]any{}
			}
			return map[string]any{"code": "failed_precondition", "message": "Stop refused for this run"}
		}),
		"PipelineService/GetBlockOutput": browserBlockOutput(),
		"SessionService/ListSessions": answer(func(_ map[string]string) map[string]any {
			listed := append([]any(nil), live...)
			if continued {
				listed = append(listed, browserBlockSession("44", "202", "Fix"))
			}
			for id, run := range launched {
				if run["state"] == "RUN_STATE_RUNNING" {
					listed = append(listed, browserBlockSession(browserSessionID(id), id, "Implement"))
				}
			}
			return map[string]any{"sessions": listed}
		}),
	}
}

func browserBlockOutput() map[string]any {
	prefix := "partial line\n\x1b[31m<em>literal</em>\x1b[0m\n"
	output := prefix + strings.Repeat("x", 262144-len(prefix))
	return map[string]any{"output": base64.StdEncoding.EncodeToString([]byte(output)), "omittedBytes": "1024"}
}

func browserSessionID(runID string) string {
	id, _ := strconv.Atoi(runID)
	return strconv.Itoa(id + 1)
}

func browserRun(id, state string) map[string]any {
	run := map[string]any{
		"id": id, "pipelineId": "17", "pipelineName": "Checked change", "workDir": "/work/shop",
		"projectName": "shop", "title": "Checked change " + id,
		"state": "RUN_STATE_" + state, "startedBy": "RUN_STARTER_OPERATOR", "startedAt": "2026-12-29T02:00:00Z",
	}
	walk := browserExecutions(run)
	if state != "RUNNING" {
		run["endedAt"] = walk[len(walk)-1]["endedAt"]
	}
	current := make([]map[string]any, 0)
	for _, execution := range walk {
		if execution["earlier"] != true {
			current = append(current, execution)
		}
	}
	run["executions"] = current
	return run
}

func browserExecutions(run map[string]any) []map[string]any {
	running := run["state"] == "RUN_STATE_RUNNING"
	failed := run["state"] == "RUN_STATE_FAILED"
	base, implement, firstFix, fixes := 103, 7, 41, 1
	switch run["id"] {
	case "202":
		base, implement, firstFix, fixes = 120, 47, 42, 3
	case "200":
		base, implement, firstFix = 90, 49, 45
	}
	if id, _ := strconv.Atoi(run["id"].(string)); id >= 203 {
		return browserStartedExecution(run, id)
	}
	history := browserHistory{next: base}
	history.now, _ = time.Parse(time.RFC3339, run["startedAt"].(string))
	history.rounds(implement, firstFix, fixes)
	history.finish(running, failed, run["id"] == "202", fixes)
	return history.executions
}

func browserStartedExecution(run map[string]any, id int) []map[string]any {
	state := "BLOCK_STATE_RUNNING"
	if run["endedAt"] != nil {
		state = "BLOCK_STATE_STOPPED"
	}
	row := map[string]any{
		"id": strconv.Itoa(140 + id - 203), "block": "Implement", "attempt": 1,
		"state": state, "startedAt": run["startedAt"], "sessionId": browserSessionID(run["id"].(string)),
	}
	if run["endedAt"] != nil {
		row["endedAt"] = run["endedAt"]
	}
	return []map[string]any{row}
}

type browserHistory struct {
	next       int
	now        time.Time
	executions []map[string]any
}

func (h *browserHistory) add(block, state string, attempt, minutes int) map[string]any {
	row := map[string]any{
		"id": strconv.Itoa(h.next), "block": block, "attempt": attempt,
		"state": "BLOCK_STATE_" + state, "startedAt": h.now.Format(time.RFC3339),
	}
	if state != "RUNNING" {
		h.now = h.now.Add(time.Duration(minutes) * time.Minute)
		row["endedAt"] = h.now.Format(time.RFC3339)
	}
	h.next++
	h.executions = append(h.executions, row)
	return row
}

func (h *browserHistory) rounds(implement, firstFix, fixes int) {
	first := h.add("Implement", "DONE", 1, 1)
	first["sessionId"] = strconv.Itoa(implement)
	first["held"] = []string{"Lint"}
	for attempt := 1; attempt <= fixes; attempt++ {
		lint := h.add("Lint", "FAILED", attempt, 1)
		lint["earlier"] = true
		lint["held"] = []string{"Fix"}
		minutes := 5
		if attempt == 3 {
			minutes = 8
		}
		fix := h.add("Fix", "DONE", attempt, minutes)
		fix["earlier"] = true
		fix["held"] = []string{"Lint"}
		fix["sessionId"] = strconv.Itoa(firstFix + attempt - 1)
	}
}

func (h *browserHistory) finish(running, failed, continued bool, fixes int) {
	switch {
	case running:
		attempt := fixes + 1
		if continued {
			lint := h.add("Lint", "FAILED", attempt, 1)
			lint["earlier"], lint["deadEnd"], lint["exitStatus"] = true, true, 2
			h.add("Fix", "SKIPPED", fixes, 0)["earlier"] = true
			h.add("Push", "SKIPPED", 0, 0)["earlier"] = true
			attempt++
		}
		h.add("Lint", "RUNNING", attempt, 0)
	case failed:
		lint := h.add("Lint", "FAILED", fixes+1, 3)
		lint["deadEnd"] = true
		lint["exitStatus"] = 2
		h.add("Fix", "SKIPPED", fixes, 0)
		h.add("Push", "SKIPPED", 0, 0)
	default:
		h.add("Lint", "DONE", fixes+1, 1)["held"] = []string{"Push"}
		h.add("Fix", "SKIPPED", fixes, 0)
		h.add("Push", "DONE", 1, 1)
	}
}
