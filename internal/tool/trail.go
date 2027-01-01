package tool

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/pilat/coagent/internal/llmwire"
)

const toolTrailWidth = 80

const (
	trailFilePath = "file_path"
	trailPipeline = "pipeline"
)

var trailArguments = map[string]trailArgument{
	"bash": {param: "command"},
	"edit": {
		param: trailFilePath,
		path:  true,
	},
	"read": {
		param: trailFilePath,
		path:  true,
	},
	"send_file": {
		param: trailFilePath,
		path:  true,
	},
	"write": {
		param: trailFilePath,
		path:  true,
	},
	"ls": {
		param: "path",
		path:  true,
	},
	"glob":            {param: "pattern"},
	"grep":            {param: "pattern"},
	"webfetch":        {param: "url"},
	"websearch":       {param: "query"},
	"skill":           {param: "name"},
	"task":            {param: "description"},
	"list_sessions":   {param: "filter"},
	"send_to_session": {param: "message"},
	"spawn_session":   {param: "prompt"},
	"read_pipeline":   {param: trailPipeline},
	"save_pipeline":   {parent: "document", param: "name"},
	"start_run":       {param: trailPipeline},
	"send_to_block":   {param: "message"},
}

// TrailCall keeps a call's identity alongside its masked, clipped display text.
type TrailCall struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Argument string `json:"argument"`
}

type trailArgument struct {
	parent string
	param  string
	path   bool
}

// TrailLine keeps a stored call intact, including a batch, and masks before rewriting.
func TrailLine(call llmwire.ToolCall, workDir string, mask func(string) string) TrailCall {
	line := toolTrailCall(call.Name, call.Arguments, workDir, mask)
	line.ID = call.ID

	return line
}

// TrailLines expands one batch level while keeping the enclosing call's identity.
func TrailLines(calls []llmwire.ToolCall, workDir string, mask func(string) string) []TrailCall {
	var lines []TrailCall

	for _, call := range calls {
		if call.Name == "batch" {
			var batch struct {
				Calls []struct {
					Tool   string          `json:"tool"`
					Params json.RawMessage `json:"params"`
				} `json:"calls"`
			}
			if err := json.Unmarshal(call.Arguments, &batch); err == nil && len(batch.Calls) > 0 {
				for _, inner := range batch.Calls {
					line := toolTrailCall(inner.Tool, inner.Params, workDir, mask)
					line.ID = call.ID
					lines = append(lines, line)
				}

				continue
			}
		}

		lines = append(lines, TrailLine(call, workDir, mask))
	}

	return lines
}

// RenderTrail renders one step, with batch expansion and masking before all cuts.
func RenderTrail(calls []llmwire.ToolCall, workDir string, mask func(string) string) string {
	trail := TrailLines(calls, workDir, mask)
	lines := make([]string, 0, len(trail))

	for _, call := range trail {
		line := "→ " + call.Name
		if call.Argument != "" {
			line += ": `" + call.Argument + "`"
		}

		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

func toolTrailCall(name string, arguments json.RawMessage, workDir string, mask func(string) string) TrailCall {
	label := clipTrail(strings.NewReplacer("\n", "", "\r", "", "`", "").Replace(mask(name)))
	if strings.TrimSpace(label) == "" {
		label = "?"
	}

	line := TrailCall{Name: label}

	argument := trailArguments[name]
	if argument.param == "" {
		return line
	}

	var params map[string]json.RawMessage
	if err := json.Unmarshal(arguments, &params); err != nil {
		return line
	}

	if argument.parent != "" {
		var nested map[string]json.RawMessage
		if err := json.Unmarshal(params[argument.parent], &nested); err != nil {
			return line
		}

		params = nested
	}

	var value string
	if err := json.Unmarshal(params[argument.param], &value); err != nil {
		return line
	}

	value = mask(value)
	if argument.path {
		if rel, err := filepath.Rel(workDir, value); err == nil && rel != ".." &&
			!strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			value = rel
		}
	}

	value = strings.Join(strings.Fields(value), " ")
	line.Argument = clipTrail(strings.ReplaceAll(value, "`", "'"))

	return line
}

func clipTrail(value string) string {
	runes := []rune(value)
	if len(runes) > toolTrailWidth {
		return string(runes[:toolTrailWidth-1]) + "…"
	}

	return value
}
