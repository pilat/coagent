//go:build integration && linux

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type processModelMessage struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content"`
	ToolCallID string          `json:"tool_call_id"`
	ToolCalls  []struct {
		ID string `json:"id"`
	} `json:"tool_calls"`
}

type processModelRequest struct {
	Messages []processModelMessage `json:"messages"`
	Tools    []json.RawMessage     `json:"tools"`
	Context  context.Context       `json:"-"`
	Raw      []byte                `json:"-"`
}

type processToolCall struct {
	ID        string
	Name      string
	Arguments map[string]any
}

type processModelReply struct {
	Text  string
	Calls []processToolCall
}

type processScript func(processModelRequest) processModelReply

type processProvider struct {
	server  *httptest.Server
	mu      sync.Mutex
	script  processScript
	observe func([]byte)
}

func newProcessProvider(t *testing.T) *processProvider {
	t.Helper()
	p := &processProvider{}
	p.server = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.server.Close)

	return p
}

func (p *processProvider) set(script processScript) {
	p.mu.Lock()
	p.script = script
	p.mu.Unlock()
}

func (p *processProvider) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/v1/models" {
		_, _ = io.WriteString(w, `{"data":[{"id":"vendor/kept","name":"Kept","context_length":2000000,`+
			`"top_provider":{"context_length":2000000,"max_completion_tokens":1000},`+
			`"pricing":{"prompt":"0","completion":"0"}}]}`)
		return
	}
	if r.URL.Path != "/api/v1/chat/completions" {
		http.NotFound(w, r)
		return
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var request processModelRequest
	if err := json.Unmarshal(data, &request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	request.Context = r.Context()
	request.Raw = data
	p.mu.Lock()
	script := p.script
	observe := p.observe
	p.mu.Unlock()
	if observe != nil {
		observe(data)
	}

	reply := processModelReply{Text: "ready"}
	if script != nil && len(request.Tools) != 0 {
		reply = script(request)
	}
	delta := map[string]any{"content": reply.Text}
	finish := "stop"
	if len(reply.Calls) != 0 {
		finish = "tool_calls"
		calls := make([]map[string]any, 0, len(reply.Calls))
		for index, call := range reply.Calls {
			arguments, err := json.Marshal(call.Arguments)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			calls = append(calls, map[string]any{
				"index":    index,
				"id":       call.ID,
				"type":     "function",
				"function": map[string]any{"name": call.Name, "arguments": string(arguments)},
			})
		}
		delta["tool_calls"] = calls
	}
	chunk, err := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}},
		"usage":   map[string]any{"prompt_tokens": 20, "completion_tokens": 3, "total_tokens": 23},
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
}

func (r processModelRequest) result(id string) (string, bool) {
	for _, message := range slices.Backward(r.Messages) {
		if message.Role == "tool" && message.ToolCallID == id {
			return processMessageText(message.Content), true
		}
	}

	return "", false
}

func (r processModelRequest) marker() string {
	for _, message := range slices.Backward(r.Messages) {
		if message.Role != "user" {
			continue
		}
		text := processMessageText(message.Content)
		if at := strings.Index(text, "e2e:"); at >= 0 {
			return strings.Fields(text[at:])[0]
		}
	}

	return ""
}

func processMessageText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var out strings.Builder
	for _, part := range parts {
		out.WriteString(part.Text)
	}

	return out.String()
}

func processCall(id, name string, arguments map[string]any) processModelReply {
	return processModelReply{Calls: []processToolCall{{
		ID:        id,
		Name:      name,
		Arguments: arguments,
	}}}
}

func processHold(ctx context.Context, released <-chan struct{}) bool {
	select {
	case <-released:
		return true
	case <-ctx.Done():
		return false
	case <-time.After(time.Minute):
		return false
	}
}
