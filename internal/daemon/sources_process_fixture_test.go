package daemon

import (
	"encoding/json"
	"flag"
	"io"
	"os"
	"strings"
)

var sessionOpeningProcess = flag.String("session-opening-process", "", "run a stdio source fixture")

// Reusing the test image keeps MCP and hooks independent of installed shells and programs.
func runSourcesProcess(mode string) {
	if strings.HasPrefix(mode, "hook-") {
		runSourcesHook(mode)
	}
	decoder := json.NewDecoder(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for {
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := decoder.Decode(&request); err != nil {
			if err == io.EOF {
				os.Exit(0)
			}
			os.Exit(1)
		}
		if len(request.ID) == 0 {
			continue
		}
		response := map[string]any{"jsonrpc": "2.0", "id": request.ID}
		switch request.Method {
		case "initialize":
			response["result"] = map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]string{"name": mode, "version": "1"},
				"instructions":    mode + " fixture guidance.",
			}
		case "tools/list":
			name := "lookup"
			if mode == "surface" {
				name = "view"
			}
			response["result"] = map[string]any{"tools": []any{map[string]any{
				"name":        name,
				"description": mode + " fixture tool.",
				"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
			}}}
		default:
			response["error"] = map[string]any{"code": -32601, "message": "Method not found"}
		}
		if err := encoder.Encode(response); err != nil {
			os.Exit(1)
		}
	}
}

func runSourcesHook(marker string) {
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		os.Exit(1)
	}
	result := map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName":     "PreToolUse",
		"additionalContext": marker,
	}}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}
