//go:build integration

package webui

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// Scrolling checks need repeatable long answers without a running daemon.
func pageAnswers() map[string]any {
	row := strings.Repeat("| a-wide-column ", 30) + "|\n"
	answer := row + strings.Repeat("| --- ", 30) + "|\n" + row +
		"\n```go\n" + strings.Repeat("code ", 200) + "\n```\n\n" +
		strings.Repeat("w", 300) + "\n\n![A picture](https://example.com/picture.png)\n\n"
	project := map[string]any{
		"name": "shop", "workDir": "/work/shop",
	}
	boxes := []any{
		map[string]any{"workDir": "/work/shop", "projectName": "shop", "image": "image:old", "running": true},
		map[string]any{"workDir": "/work/shop", "projectName": "shop", "image": "node:22", "forImage": "node:22"},
		map[string]any{"workDir": "/work/gone", "projectName": "gone", "image": "image:old"},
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

	return map[string]any{
		"PipelineService/ListPipelines": http.HandlerFunc(pipelineAnswer),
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
		"DiscoveryService/ListBoxes":        map[string]any{"boxes": boxes, "defaultBoxImage": "image:new"},
		"DiscoveryService/ListSecrets":      map[string]any{"secrets": []any{secret}},
		"SessionService/ListSessions":       map[string]any{"sessions": []any{run, other, third}},
		"SessionService/ListSessionDetails": map[string]any{"sessions": pastRuns()},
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
}

func pipelineAnswer(w http.ResponseWriter, r *http.Request) {
	var request map[string]any
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	pipelines := []any{}
	switch request["workDir"] {
	case nil, "", "/work/shop":
		pipelines = []any{acceptancePipeline()}
	case "/work/gone":
		pipelines = []any{unlistedPipeline()}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"pipelines": pipelines})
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
	for id := 101; id <= 140; id++ {
		details = append(details, map[string]any{
			"id": strconv.Itoa(id), "workDir": "/work/shop", "projectName": "shop", "title": "Past run", "killed": true,
			"killedAt": "2026-12-28T10:00:00Z",
		})
	}

	return details
}
