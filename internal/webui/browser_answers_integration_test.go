//go:build integration

package webui

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Scrolling checks need repeatable long answers without a running daemon.
func pageAnswers(probe string) map[string]any {
	pipelines := newBrowserPipelines()
	row := strings.Repeat("| a-wide-column ", 30) + "|\n"
	answer := row + strings.Repeat("| --- ", 30) + "|\n" + row +
		"\n```go\n" + strings.Repeat("code ", 200) + "\n```\n\n" +
		strings.Repeat("w", 300) + "\n\n![A picture](https://example.com/picture.png)\n\n"
	project := map[string]any{
		"name": "shop", "workDir": "/work/shop",
	}
	secret := map[string]any{"name": "FORGE", "hosts": []any{"example.com"}}
	provider := map[string]any{
		"name":      "main",
		"driver":    "openai",
		"keySecret": "MODEL_KEY",
		"baseUrl":   "https://models.example.com/v1",
	}
	model := map[string]any{"id": "vendor/model", "provider": "main", "tags": []any{"fast"}}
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

	live := []any{run, other, third}
	if probe == "chat" {
		pipeline := pipelines.documents["17"]
		pipeline["revision"] = "2"
		pipeline["savedBy"] = "PIPELINE_AUTHOR_PROJECT_CHAT"
		pipeline["previous"] = acceptancePipeline()
	}
	if probe == "pipeline-runs" {
		run["runId"] = "201"
		live = append(live, browserBlockSession("41", "201", "Fix"))
		pipeline := pipelines.documents["17"]
		pipeline["image"] = "node:22"
		pipeline["lastRun"] = map[string]any{
			"id": "200", "state": "RUN_STATE_SUCCEEDED",
			"startedAt": time.Now().AddDate(0, 0, -1).Format(time.RFC3339),
		}
		pipeline["schedules"] = []any{map[string]any{
			"cron": "0 8 * * *", "timeZone": "UTC", "inputs": map[string]string{"task": "Check the change"},
			"nextAt": time.Now().AddDate(0, 0, 1).Format(time.RFC3339),
		}}
		alternate := acceptancePipeline()
		alternate["id"], alternate["name"], alternate["image"] = "19", "Another check", "node:22"
		pipelines.documents["19"], pipelines.nextID = alternate, 20
	}
	answers := map[string]any{
		"PipelineService/ListPipelines":  http.HandlerFunc(pipelines.list),
		"PipelineService/SavePipeline":   http.HandlerFunc(pipelines.save),
		"PipelineService/RemovePipeline": http.HandlerFunc(pipelines.remove),
		"ConfigurationService/GetConfiguration": map[string]any{
			"revision":         "browser-fixture",
			"secretNames":      []any{"FORGE"},
			"providerKeyNames": []any{"MODEL_KEY"},
			"restartPending":   true,
			"pending":          []any{map[string]any{"kind": "KIND_OTHER", "change": "CHANGE_CHANGED"}},
			"saved": map[string]any{
				"defaultBoxImage": "image:new",
				"boxSecrets":      []any{secret},
				"providers":       []any{provider},
				"models":          []any{model},
				"defaultModel":    "vendor/model",
			},
			"inUse": map[string]any{
				"defaultBoxImage": "image:new",
				"boxSecrets":      []any{secret},
				"providers":       []any{provider},
				"models":          []any{model},
				"defaultModel":    "vendor/model",
			},
		},
		"ConfigurationService/ListProviderModels":  map[string]any{"modelIds": []any{"vendor/model"}},
		"ConfigurationService/ChangeConfiguration": map[string]any{"revision": "browser-fixture"},
		"DiscoveryService/ListModels": map[string]any{
			"models": []any{
				map[string]any{
					"id":            "vendor/model",
					"name":          "Test model",
					"displayName":   "main/Test model",
					"contextWindow": "100000",
				},
			},
		},
		"DiscoveryService/ListProjects":     map[string]any{"projects": []any{project, notes, encoded}},
		"DiscoveryService/ListSecrets":      map[string]any{"secrets": []any{secret}},
		"SessionService/ListSessionDetails": map[string]any{"sessions": pastRuns()},
		"SessionService/OpenProjectChat":    map[string]any{"sessionId": "71"},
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
		"SessionService/GetBackgroundProcessOutput": map[string]any{
			"output": base64.StdEncoding.EncodeToString([]byte("ready\n")),
		},
		"OutputService/ListOutput": map[string]any{"rows": rows},
	}
	maps.Copy(answers, browserRunAnswers(pipelines, live))
	if probe == "" {
		answers["PipelineService/StartRun"] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(500 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"code":"unavailable","message":"Start refused"}`))
		})
	}
	return answers
}

func registerBrowserBoxAnswers(mux *http.ServeMux) {
	boxes := []map[string]any{
		{"workDir": "/work/shop", "projectName": "shop", "image": "image:old", "containerId": strings.Repeat("a", 64)},
		{
			"workDir":     "/work/shop",
			"projectName": "shop",
			"image":       "node:22",
			"forImage":    "node:22",
			"containerId": strings.Repeat("b", 64),
		},
		{"workDir": "/work/gone", "projectName": "gone", "image": "image:old", "containerId": strings.Repeat("c", 64)},
	}
	var boxStopped atomic.Bool
	mux.HandleFunc("POST /coagent.v1.DiscoveryService/ListBoxes", func(w http.ResponseWriter, _ *http.Request) {
		shop := maps.Clone(boxes[0])
		shop["running"] = !boxStopped.Load()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"boxes": []map[string]any{shop, boxes[1], boxes[2]}, "defaultBoxImage": "image:new",
		})
	})
	mux.HandleFunc("POST /coagent.v1.DiscoveryService/StopBox", func(w http.ResponseWriter, _ *http.Request) {
		boxStopped.Store(true)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	})
	mux.HandleFunc("POST /probe-start-shop-box", func(w http.ResponseWriter, _ *http.Request) {
		boxStopped.Store(false)
		w.WriteHeader(http.StatusNoContent)
	})
}

func browserBlockSession(id, runID, title string) map[string]any {
	return map[string]any{
		"id": id, "runId": runID, "title": title, "projectWorkDir": "/work/shop",
		"projectName": "shop", "state": "RUNTIME_STATE_IDLE", "turnOver": true,
	}
}

func unlistedPipeline() map[string]any {
	return map[string]any{
		"id": "18", "workDir": "/work/gone", "name": "Unlisted pipeline", "revision": "1", "image": "python:3",
		"blocks": []any{
			map[string]any{"name": "Inspect", "kind": "BLOCK_KIND_BASH", "script": "printf scoped"},
		},
		"connections": []any{map[string]any{"to": "Inspect", "on": "CONNECTION_OUTCOME_SUCCESS"}},
	}
}

func acceptancePipeline() map[string]any {
	return map[string]any{
		"id": "17", "workDir": "/work/shop", "name": "Checked change", "revision": "1",
		"inputs": []any{map[string]any{"name": "task", "required": true, "multiline": true}},
		"blocks": []any{
			map[string]any{
				"name": "Implement",
				"kind": "BLOCK_KIND_AI",
				"ai":   map[string]any{"message": "{{input.task}}"},
			},
			map[string]any{"name": "Lint", "kind": "BLOCK_KIND_BASH", "script": "make lint"},
			map[string]any{"name": "Push", "kind": "BLOCK_KIND_BASH", "script": "git push"},
			map[string]any{"name": "Fix", "kind": "BLOCK_KIND_AI", "ai": map[string]any{"message": "{{Lint.errors}}"}},
		},
		"connections": []any{
			map[string]any{"to": "Implement", "on": "CONNECTION_OUTCOME_SUCCESS"},
			map[string]any{"from": "Implement", "to": "Lint", "on": "CONNECTION_OUTCOME_SUCCESS"},
			map[string]any{"from": "Lint", "to": "Push", "on": "CONNECTION_OUTCOME_SUCCESS"},
			map[string]any{"from": "Lint", "to": "Fix", "on": "CONNECTION_OUTCOME_FAILURE", "limit": 3},
			map[string]any{"from": "Fix", "to": "Lint", "on": "CONNECTION_OUTCOME_SUCCESS"},
		},
	}
}

func pastRuns() []any {
	var details []any
	for _, pair := range [][2]string{{"41", "201"}, {"42", "202"}, {"43", "202"}, {"44", "202"}, {"45", "200"}} {
		details = append(details, map[string]any{
			"id": pair[0], "runId": pair[1], "title": "Fix", "workDir": "/work/shop", "projectName": "shop",
		})
	}
	for id := 101; id <= 140; id++ {
		details = append(details, map[string]any{
			"id": strconv.Itoa(id), "workDir": "/work/shop", "projectName": "shop", "title": "Past run", "killed": true,
			"killedAt": "2026-12-28T10:00:00Z",
		})
	}

	return details
}

func browserInputTitle(pipeline map[string]any, inputJSON string) string {
	var inputs map[string]string
	_ = json.Unmarshal([]byte(inputJSON), &inputs)
	for _, field := range pipeline["inputs"].([]any) {
		name := field.(map[string]any)["name"].(string)
		if value := strings.TrimSpace(inputs[name]); value != "" {
			line, _, _ := strings.Cut(value, "\n")
			return strings.TrimSpace(line)
		}
	}
	return ""
}

func browserLongCommandRun(image any) map[string]any {
	const command = "Regenerate the search index and check it"
	run := browserRun("199", "FAILED")
	pipeline := acceptancePipeline()
	run["image"], pipeline["image"] = image, image
	blocks := pipeline["blocks"].([]any)
	blocks[1].(map[string]any)["name"] = command
	blocks[3].(map[string]any)["ai"].(map[string]any)["message"] = "Fix the search index"
	for _, wire := range pipeline["connections"].([]any) {
		connection := wire.(map[string]any)
		for _, end := range []string{"from", "to"} {
			if connection[end] == "Lint" {
				connection[end] = command
			}
		}
		if connection["limit"] != nil {
			connection["limit"] = 2
		}
	}
	history := browserHistory{next: 60}
	history.now, _ = time.Parse(time.RFC3339, run["startedAt"].(string))
	history.rounds(57, 58, 2)
	history.finish(false, true, false, 2)
	current := make([]map[string]any, 0)
	for _, execution := range history.executions {
		if execution["block"] == "Lint" {
			execution["block"], execution["exitStatus"] = command, 137
		}
		if targets, ok := execution["held"].([]string); ok && targets[0] == "Lint" {
			execution["held"] = []string{command}
		}
		if execution["earlier"] != true {
			current = append(current, execution)
		}
	}
	run["executions"], run["endedAt"] = current, history.now.Format(time.RFC3339)
	return map[string]any{"run": run, "pipeline": pipeline, "executions": history.executions}
}
