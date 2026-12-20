package daemon

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/tool"
)

var updateSessionOpening = flag.Bool("update-session-opening", false, "rewrite testdata/session_opening")

func TestHarnessScenario_SessionOpeningBytes(t *testing.T) {
	if *sessionOpeningProcess != "" {
		runSourcesProcess(*sessionOpeningProcess)
		return
	}
	for _, tc := range []struct {
		name      string
		agentType string
	}{
		{name: "root"},
		{name: "general", agentType: "general"},
		{name: "marketplace", agentType: "plug:market-type"},
		{name: "explore", agentType: "explore"},
		{name: "browser", agentType: "browser"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSourcesFixture(t)
			requests := &sourcesRequests{}
			h := f.harness(t, openingSourcesRespond(tc.agentType), requests)
			f.addMCP(t, h)
			_, err := h.memories.SaveMemory(h.ctx, h.projectID, "Fixture memory text.")
			require.NoError(t, err)
			root := h.send("OPEN_ROOT read the fixture", nil)
			id := root
			if tc.agentType != "" {
				id = h.waitLink(root, "opening-child").ChildID
				h.waitDelivered(id)
			}
			h.waitAnswer(root, "opening done")
			request := requests.forSession(t, id)[0]
			assertOpeningSources(t, request, tc.agentType)
			got := sessionOpeningText(t, request, f.home)
			path := filepath.Join("testdata", "session_opening", tc.name+".txt")
			if *updateSessionOpening {
				writeSourcesFile(t, path, got)
				return
			}
			want, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, string(want), got)
		})
	}
}

func openingSourcesRespond(agentType string) func(string, []llmwire.Message) *llmwire.Response {
	return func(_ string, messages []llmwire.Message) *llmwire.Response {
		if agentType == "" || hasUserContaining(messages, "OPEN_CHILD") || hasToolResultFor(messages, tool.IDTask) {
			return textReply("opening done")
		}
		args, err := json.Marshal(map[string]string{
			"prompt":        "OPEN_CHILD read the fixture",
			"description":   "opening fixture",
			"subagent_type": agentType,
		})
		if err != nil {
			panic(err)
		}
		return callReply("opening-child", tool.IDTask, string(args))
	}
}

func assertOpeningSources(t *testing.T, request providerRequest, agentType string) {
	t.Helper()
	system := providerSystemText(request)
	users := openingUserTexts(t, request)
	lean := agentType == "explore" || agentType == "browser"
	assert.Contains(t, system, "You are running on Fixture Display (fake-model), effort high.")
	if agentType == "" {
		require.True(t, containsOpeningTool(request, tool.IDTask))
	}
	if containsOpeningTool(request, tool.IDTask) {
		for _, entry := range request.Tools {
			if entry.Function.Name == tool.IDTask {
				assert.Contains(t, entry.Function.Description,
					"- fake-model: Fixture Primary (tags: coding, careful)\n"+
						"- fixture-fast: Fixture Fast (tags: fast)\n")
			}
		}
	}
	for _, marker := range []string{"Global instructions before.", "Project instructions.", "Fixture memory text."} {
		assert.Equal(t, !lean, strings.Contains(strings.Join(users, "\n"), marker), marker)
	}
	for _, name := range []string{"global-guide", "plug:market-guide", "project-guide"} {
		assert.Equal(t, !lean, strings.Contains(system, "**"+name+"**"), name)
	}
	assert.Equal(t, agentType == "browser", strings.Contains(system, "surface fixture guidance."))
	assert.Equal(t, agentType == "browser", containsOpeningTool(request, "mcp__surface__view"))
	assert.Equal(t, !lean, strings.Contains(system, "ordinary fixture guidance."))
	assert.Equal(t, !lean, containsOpeningTool(request, "mcp__ordinary__lookup"))
	if agentType == "plug:market-type" {
		assert.True(t, strings.HasPrefix(system, "Marketplace type prompt."))
	}
	if agentType == "" {
		for _, name := range []string{"global-type", "plug:market-type", "project-type"} {
			assert.Contains(t, system, "**"+name+"**")
		}
	}
}

func containsOpeningTool(request providerRequest, name string) bool {
	for _, entry := range request.Tools {
		if entry.Function.Name == name {
			return true
		}
	}
	return false
}

func openingUserTexts(t *testing.T, request providerRequest) []string {
	t.Helper()
	var users []string
	systems := 0
	for _, message := range request.Messages {
		if message.Role == llmwire.RoleSystem {
			systems++
			continue
		}
		require.Equal(t, llmwire.RoleUser, message.Role)
		var content string
		require.NoError(t, json.Unmarshal(message.Content, &content))
		users = append(users, content)
	}
	require.Equal(t, 1, systems)
	require.NotEmpty(t, users)
	return users
}

func sessionOpeningText(t *testing.T, request providerRequest, home string) string {
	t.Helper()
	var out strings.Builder
	out.WriteString("SYSTEM\n" + providerSystemText(request))
	out.WriteString("\n\nTOOLS\n")
	for _, entry := range request.Tools {
		schema := entry.Function
		if schema.Name == tool.IDSchedule {
			schema.Description = normalizeOpeningSchedule(t, schema.Description)
		}
		out.WriteString("\n" + schema.Name + "\n" + schema.Description + "\n")
		require.True(t, json.Valid(schema.Parameters), "invalid parameters for %s", schema.Name)
		out.Write(schema.Parameters)
		out.WriteString("\n")
	}
	// The opening preferences and the stamped task are separate user rows; retain both in full.
	for index, text := range openingUserTexts(t, request) {
		fmt.Fprintf(&out, "\nUSER %d\n%s\n", index+1, normalizeOpeningTimestamp(t, text))
	}
	text := strings.ReplaceAll(out.String(), home, "<home>")
	platform := "- Platform: " + runtime.GOOS + "/" + runtime.GOARCH + "\n"
	require.Equal(t, 1, strings.Count(text, platform))
	return strings.Replace(text, platform, "- Platform: PLATFORM\n", 1)
}

func normalizeOpeningSchedule(t *testing.T, description string) string {
	t.Helper()
	zone := time.Local.String()
	_, offset := time.Now().In(time.Local).Zone()
	local := fmt.Sprintf("local timezone (%s, UTC%+d)", zone, offset/3600)
	example := "= 9:00 AM " + zone + " daily"
	require.Equal(t, 1, strings.Count(description, local))
	require.Equal(t, 1, strings.Count(description, example))
	description = strings.Replace(description, local, "local timezone (ZONE, UTC+0)", 1)
	return strings.Replace(description, example, "= 9:00 AM ZONE daily", 1)
}

func normalizeOpeningTimestamp(t *testing.T, text string) string {
	t.Helper()
	if !strings.HasPrefix(text, "[+") {
		return text
	}
	stamp, body, found := strings.Cut(text, "] ")
	require.True(t, found)
	elapsed, date, found := strings.Cut(strings.TrimPrefix(stamp, "["), " ")
	require.True(t, found)
	_, err := time.ParseDuration(elapsed)
	require.NoError(t, err)
	const layout = "Mon 2006-01-02 15:04 MST -07:00"
	parsed, err := time.Parse(layout, date)
	require.NoError(t, err)
	require.Equal(t, date, parsed.Format(layout))
	return "[TIMESTAMP] " + body
}
