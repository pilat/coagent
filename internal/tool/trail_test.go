package tool

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
)

func TestRenderToolTrail_ArgumentsAndNames(t *testing.T) {
	for _, tt := range []struct{ name, args, want string }{
		{"bash", `{"command":"go test * ~~x~~"}`, "→ bash: `go test * ~~x~~`"},
		{"read", `{"file_path":"/project/src/main.go"}`, "→ read: `src/main.go`"},
		{"write", `{"file_path":"/project/new.go"}`, "→ write: `new.go`"},
		{"edit", `{"file_path":"/project/main.go"}`, "→ edit: `main.go`"},
		{"grep", `{"pattern":"func main"}`, "→ grep: `func main`"},
		{"glob", `{"pattern":"**/*.go"}`, "→ glob: `**/*.go`"},
		{"ls", `{"path":"/project"}`, "→ ls: `.`"},
		{"webfetch", `{"url":"https://example.test"}`, "→ webfetch: `https://example.test`"},
		{"websearch", `{"query":"Go context"}`, "→ websearch: `Go context`"},
		{"task", `{"description":"inspect store"}`, "→ task: `inspect store`"},
		{"skill", `{"name":"review"}`, "→ skill: `review`"},
		{"read", `{"file_path":"/outside/main.go"}`, "→ read: `/outside/main.go`"},
		{"read", `{"file_path":"/project-other/main.go"}`, "→ read: `/project-other/main.go`"},
		{"read", `{"file_path":"/project/../main.go"}`, "→ read: `/project/../main.go`"},
		{"read", `{"file_path":"/project/..cache/file"}`, "→ read: `..cache/file`"},
		{"ls", `{"path":"src"}`, "→ ls: `src`"},
		{"bash", `{"command":"\t go\n test\r\n ./...  "}`, "→ bash: `go test ./...`"},
		{"bash", "{\"command\":\"echo `date`\"}", "→ bash: `echo 'date'`"},
		{"bash", `{}`, "→ bash"},
		{"bash", `{"command":42}`, "→ bash"},
		{"bash", `{"command":null}`, "→ bash"},
		{"bash", `{"command":" \n\t"}`, "→ bash"},
		{"bash", `{`, "→ bash"},
		{"mcp__docs__search", `{"query":"hidden"}`, "→ mcp__docs__search"},
		{"unknown", `{"command":"hidden"}`, "→ unknown"},
		{"apply_patch", `{"patch":"hidden"}`, "→ apply_patch"},
		{"todowrite", `{}`, "→ todowrite"},
		{"memory_save", `{"text":"hidden"}`, "→ memory_save"},
		{"lsp", `{}`, "→ lsp"},
		{"tail", `{}`, "→ tail"},
		{"sleep", `{}`, "→ sleep"},
		{"schedule", `{}`, "→ schedule"},
		{"bad\n`name\r", `{}`, "→ badname"},
		{strings.Repeat("界", 81), `{}`, "→ " + strings.Repeat("界", 79) + "…"},
	} {
		t.Run(tt.name+tt.args, func(t *testing.T) {
			t.Parallel()
			assert.Equal(
				t,
				tt.want,
				RenderTrail([]llmwire.ToolCall{{Name: tt.name, Arguments: []byte(tt.args)}}, "/project", trailMask),
			)
		})
	}
}

func TestRenderToolTrail_SaveNamesTheDocumentWithMaskingAndClipping(t *testing.T) {
	t.Parallel()

	name := "Ship `now` trail-test-registered-secret " + strings.Repeat("界", 80)
	args, err := json.Marshal(map[string]any{
		"pipeline_id": 8, "document": map[string]string{"name": name},
	})
	require.NoError(t, err)
	const prefix = "Ship 'now' [REDACTED] "
	want := prefix + strings.Repeat("界", 79-len(prefix)) + "…"
	assert.Equal(t, "→ save_pipeline: `"+want+"`",
		RenderTrail([]llmwire.ToolCall{{Name: "save_pipeline", Arguments: args}}, "/project", trailMask))
}

func TestRenderToolTrail_BatchOrderAndFallback(t *testing.T) {
	for _, tt := range []struct{ name, args, want string }{
		{
			"expanded", `{"calls":[{"tool":"read","params":{"file_path":"/project/a.go"}},{"tool":"grep","params":{"pattern":"abc"}}]}`,
			"→ read: `a.go`\n→ grep: `abc`",
		},
		{
			"nested", `{"calls":[{"tool":"batch","params":{"calls":[{"tool":"read"}]}},{"params":{}},{"tool":"  ","params":{}}]}`,
			"→ batch\n→ ?\n→ ?",
		},
		{"invalid JSON", `{`, "→ batch"},
		{"invalid calls", `{"calls":42}`, "→ batch"},
		{"missing calls", `{}`, "→ batch"},
		{"empty calls", `{"calls":[]}`, "→ batch"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want+"\n→ sleep", RenderTrail([]llmwire.ToolCall{
				{Name: "batch", Arguments: []byte(tt.args)}, {Name: "sleep", Arguments: []byte(`{}`)},
			}, "/project", trailMask))
		})
	}
}

func TestRenderToolTrail_ClipsRunesAfterRedaction(t *testing.T) {
	secret := "trail-test-registered-secret"
	for _, value := range []string{strings.Repeat("界", 80), strings.Repeat("界", 81), strings.Repeat("界", 74) + secret} {
		args, err := json.Marshal(map[string]string{"command": value})
		require.NoError(t, err)
		want := strings.Repeat("界", 80)
		if len([]rune(value)) > 80 {
			want = strings.Repeat("界", 79) + "…"
		}
		if strings.Contains(value, secret) {
			want = strings.Repeat("界", 74) + "[REDA…"
		}
		assert.Equal(
			t,
			"→ bash: `"+want+"`",
			RenderTrail([]llmwire.ToolCall{{Name: "bash", Arguments: args}}, "/project", trailMask),
		)
	}
}

func TestRenderToolTrail_AToolWithoutAnEntryShowsOnlyItsName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		args string
		want string
	}{
		{
			name: "unknown",
			args: `{"command":"hidden"}`,
			want: "→ unknown",
		},
		{
			name: `send_to_session`,
			args: `{"session_id":7,"message":"old message"}`,
			want: `→ send_to_session`,
		},
		{
			name: "mcp__docs__search",
			args: `{"query":"hidden"}`,
			want: "→ mcp__docs__search",
		},
		{
			name: "batch",
			args: `{"calls":[{"tool":"unknown","params":{"command":"hidden"}},{"tool":"mcp__docs__search","params":{"query":"hidden"}}]}`,
			want: "→ unknown\n→ mcp__docs__search",
		},
	} {
		assert.Equal(t, tc.want, RenderTrail([]llmwire.ToolCall{
			{Name: tc.name, Arguments: []byte(tc.args)},
		}, "/project", trailMask))
	}
}

func TestTrailLine_MasksTheNameBeforeClipping(t *testing.T) {
	t.Parallel()
	call := llmwire.ToolCall{Name: strings.Repeat("界", 74) + "trail-test-registered-secret"}
	assert.Equal(t, strings.Repeat("界", 74)+"[REDA…", TrailLine(call, "", trailMask).Name)
}

func TestTrailArguments_NameOnlyKnownTools(t *testing.T) {
	t.Parallel()
	names := []string{
		"bash", "edit", "read", "send_file", "write", "ls", "glob", "grep",
		"webfetch", "websearch", "skill", "task",
		"read_pipeline", "save_pipeline", "start_run", "send_to_block",
	}
	assert.Len(t, trailArguments, len(names))
	for name := range trailArguments {
		assert.Contains(t, names, name)
	}
}

func trailMask(value string) string {
	return strings.ReplaceAll(value, "trail-test-registered-secret", "[REDACTED]")
}
