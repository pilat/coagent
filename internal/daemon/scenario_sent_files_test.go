package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
)

func TestHarnessScenario_SendFileRefusesARegisteredSecret(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasToolResultFor(messages, "send_file") {
			return textReply("file refused")
		}

		return callReply("refused-file", "send_file", `{"file_path":"report.txt"}`)
	}})
	const registered = "made-up-file-secret"
	logger.SetRedactedValues([]string{registered})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	require.NoError(
		t,
		os.WriteFile(filepath.Join(h.workDir(), "report.txt"), []byte("before "+registered+" after"), 0o600),
	)
	root := h.ask("send the report", "file refused")
	result := lastToolResultContent(h.messages(root), "send_file")
	assert.Contains(
		t,
		result,
		"not sent: the file contains a credential from coagent's configuration; remove it and send the file again",
	)
	assert.NotContains(t, result, registered)

	for _, row := range h.outbox(root) {
		assert.False(t, strings.HasPrefix(row.Content, "📎 "))
		assert.NotContains(t, row.Content, registered)
	}

	project, err := coagenthome.ProcessProjectDir(h.projectID)
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(project, coagenthome.SentFilesDirName))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestHarnessScenario_SendFileAnnouncesOneRow(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if toolResultForCallID(messages, "send-report") != nil {
			return textReply("Report ready.")
		}

		return callReply("send-report", "send_file", `{"file_path":"report.txt"}`)
	}})
	source := filepath.Join(h.workDir(), "report.txt")
	require.NoError(t, os.WriteFile(source, []byte("the report"), 0o600))
	root := h.ask("send the report", "Report ready.")
	var fileRows []outboxRow
	for _, row := range h.outbox(root) {
		if strings.HasPrefix(row.Content, "📎 report.txt (") {
			fileRows = append(fileRows, row)
		}
	}

	require.Len(t, fileRows, 1, "send_file must announce one copied file; transcript: %v", h.messages(root))
	row := fileRows[0]
	var attributes string
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		`SELECT attributes FROM session_outbox WHERE id = ?`, row.ID).Scan(&attributes))
	var decoded map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(attributes), &decoded))
	var file struct {
		Path string `json:"path"`
		Size int64  `json:"size"`
	}
	require.NoError(t, json.Unmarshal(decoded["file"], &file))
	project, err := coagenthome.ProcessProjectDir(h.projectID)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(file.Path, filepath.Join(project, "sent-files", strconv.FormatInt(root, 10))+"/"))
	assert.Equal(t, int64(len("the report")), file.Size)
	var contents []string
	for _, output := range h.outbox(root) {
		if output.Type == "message" {
			contents = append(contents, output.Content)
		}
	}

	assert.Equal(t, []string{"→ send_file: `report.txt`", row.Content, "Report ready."}, contents)
	require.NoError(t, os.WriteFile(source, []byte("changed"), 0o600))
	content, err := os.ReadFile(file.Path)
	require.NoError(t, err)
	assert.Equal(t, "the report", string(content))
	part, err := h.mgr.OutputFile(h.ctx, root, row.ID, 4, controllerapi.MaxOutputFileBytes)
	require.NoError(t, err)
	assert.Equal(t, "report", string(part.Content))
	assert.Zero(t, part.OmittedBytes)
	before := h.outbox(root)
	second := h.restart(nil)
	second.resume()
	assert.Equal(t, before, second.outbox(root))
}

func TestHarnessScenario_BatchSendsEveryFile(t *testing.T) {
	for _, failSibling := range []bool{false, true} {
		t.Run(strconv.FormatBool(failSibling), func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
				if toolResultForCallID(messages, "send-batch") != nil {
					return textReply("Files ready.")
				}

				calls := `{"calls":[{"tool":"send_file","params":{"file_path":"one.txt"}},{"tool":"send_file","params":{"file_path":"two.txt"}}`
				if failSibling {
					calls += `,{"tool":"send_file","params":{"file_path":"missing.txt"}}`
				}

				return callReply("send-batch", "batch", calls+` ]}`)
			}})

			for _, name := range []string{"one.txt", "two.txt"} {
				require.NoError(t, os.WriteFile(filepath.Join(h.workDir(), name), []byte(name), 0o600))
			}

			root := h.ask("send both files", "Files ready.")
			rows, err := h.store.ChatOutputs(h.ctx, root, 0, 100)
			require.NoError(t, err)
			var names []string
			for _, row := range rows {
				if row.File != nil {
					names = append(names, filepath.Base(row.File.Path))
					assert.Equal(t, "notice", row.Kind)
				}
			}

			assert.Equal(t, []string{"one.txt", "two.txt"}, names)
			result := toolResultForCallID(h.messages(root), "send-batch")
			require.NotNil(t, result)
			assert.Equal(t, failSibling, result.ToolError)
			assert.Contains(t, result.Content, "Sent one.txt")
			assert.Contains(t, result.Content, "Sent two.txt")
		})
	}
}
