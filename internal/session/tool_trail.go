package session

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/tool"
)

const toolTrailWidth = 80

// TrailCall is one tool trail line as data: the tool's label and its clipped main argument.
type TrailCall struct {
	ID       string
	Name     string
	Argument string
}

// ToolTrailCall keeps the stored call intact, including a batch.
func ToolTrailCall(call llmwire.ToolCall, reg *tool.Registry, workDir string) TrailCall {
	line := toolTrailCall(call.Name, call.Arguments, reg, workDir)
	line.ID = call.ID

	return line
}

// ToolTrailCalls renders calls as the tool trail does, a batch expanded into its inner calls;
// reg names each tool's main argument and may hold argument-only declarers.
func ToolTrailCalls(calls []llmwire.ToolCall, reg *tool.Registry, workDir string) []TrailCall {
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
					line := toolTrailCall(inner.Tool, inner.Params, reg, workDir)
					line.ID = call.ID
					lines = append(lines, line)
				}

				continue
			}
		}

		lines = append(lines, ToolTrailCall(call, reg, workDir))
	}

	return lines
}

func renderToolTrail(calls []llmwire.ToolCall, reg *tool.Registry, workDir string) string {
	trail := ToolTrailCalls(calls, reg, workDir)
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

func toolTrailCall(name string, arguments json.RawMessage, reg *tool.Registry, workDir string) TrailCall {
	label := clipToolTrail(strings.NewReplacer("\n", "", "\r", "", "`", "").Replace(name))
	if strings.TrimSpace(label) == "" {
		label = "?"
	}

	line := TrailCall{Name: label}

	argument := toolTrailArgument(reg, name)
	if argument.Param == "" {
		return line
	}

	var params map[string]json.RawMessage
	if err := json.Unmarshal(arguments, &params); err != nil {
		return line
	}

	var value string
	if err := json.Unmarshal(params[argument.Param], &value); err != nil {
		return line
	}

	value = logger.Redact(value)
	if argument.Path {
		if rel, err := filepath.Rel(workDir, value); err == nil && rel != ".." &&
			!strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			value = rel
		}
	}

	value = strings.Join(strings.Fields(value), " ")
	line.Argument = clipToolTrail(strings.ReplaceAll(value, "`", "'"))

	return line
}

func toolTrailArgument(reg *tool.Registry, name string) tool.TrailArgument {
	if name == tool.IDTask {
		return tool.TrailArgument{Param: "description"}
	}

	if reg == nil {
		return tool.TrailArgument{}
	}

	if declarer, ok := reg.Get(name).(tool.TrailDeclarer); ok {
		return declarer.TrailArgument()
	}

	return tool.TrailArgument{}
}

func clipToolTrail(value string) string {
	runes := []rune(value)
	if len(runes) > toolTrailWidth {
		return string(runes[:toolTrailWidth-1]) + "…"
	}

	return value
}

// CompactionSummaryText returns the text of a stored compaction summary, possibly clipped, without its marks.
func CompactionSummaryText(content string) (string, bool) {
	body, ok := strings.CutPrefix(content, compactionMarkOpen)
	if !ok {
		return "", false
	}

	return strings.TrimSpace(strings.TrimSuffix(body, compactionMarkClose)), true
}
