package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/transcript"
)

func TestSubagentReads_MaskSecretsBeforeTheyClip(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	secret := "MASK_PRIVATE_SECRET"
	logger.SetRedactedValues([]string{secret, "PRIVATE  TWO_SPACES", "PRIVATE\nLINE_BREAK"})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	seedProcessCalls(
		t,
		h,
		root,
		[]llmwire.ToolCall{{ID: "spawn", Name: "task", Arguments: []byte(`{"description":"inspect ` + secret + `"}`)}},
	)
	child := h.createChild(root, subagent.Link{TaskCallID: "spawn"})
	_, err := h.db.ExecContext(
		h.ctx,
		"UPDATE subagent_rounds SET from_message_id = (SELECT MAX(id) FROM messages WHERE session_id = ?) WHERE child_id = ?",
		root,
		child,
	)
	require.NoError(t, err)

	preview := strings.Repeat("p", 195) + secret + " tail"
	_, err = h.db.ExecContext(h.ctx, "UPDATE subagent_links SET result = ? WHERE child_id = ?", preview, child)
	require.NoError(t, err)

	texts := []string{
		strings.Repeat("r", 395) + secret + " tail",
		strings.Repeat("u", 3995) + secret + " tail",
		"short " + string([]byte{0xe9}),
		strings.Repeat("l", 390) + string([]byte{0xe9}) + " tail beyond the limit",
	}
	roles := []string{llmwire.RoleTool, llmwire.RoleUser, llmwire.RoleTool, llmwire.RoleTool}

	for i, text := range texts {
		_, err = h.store.Commit(h.ctx, sessionstore.Commit{
			SessionID: child,
			Messages: []*transcript.Message{{
				Role:    roles[i],
				Content: text,
			}},
		})
		require.NoError(t, err)
	}

	control := toolCallController(t, h)
	rows, _, err := control.SubagentMessages(h.ctx, child, 0, 100)
	require.NoError(t, err)

	for i, text := range texts {
		found := false

		for _, row := range rows {
			prefix := strings.ToValidUTF8(logger.Redact(text), "�")
			width := 400
			if roles[i] != llmwire.RoleTool {
				width = 4000
			}

			runes := []rune(prefix)
			want := string(runes[:min(width, len(runes))])
			if row.Text == want {
				assert.True(t, utf8.ValidString(row.Text))
				assert.Equal(t, len(runes) > width, row.Clipped)
				found = true
			}
		}

		assert.True(t, found, "masked text %d not served", i)
	}

	info := h.subagentOf(root, child)
	assert.Equal(t, "inspect [REDACTED]", info.Description)
	assert.Equal(t, strings.Repeat("p", 195)+"[REDA", info.ResultPreview)

	for _, tc := range []struct {
		id          string
		description string
		want        string
	}{
		{id: "spaces", description: "inspect PRIVATE  TWO_SPACES now", want: "inspect [REDACTED] now"},
		{id: "newline", description: "inspect PRIVATE\nLINE_BREAK now", want: "inspect [REDACTED] now"},
		{id: "ordinary", description: "\tinspect  ordinary\n files \r\n", want: "inspect ordinary files"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			args, err := json.Marshal(map[string]string{"description": tc.description})
			require.NoError(t, err)

			seedProcessCalls(t, h, root, []llmwire.ToolCall{{ID: tc.id, Name: "task", Arguments: args}})
			describedChild := h.createChild(root, subagent.Link{TaskCallID: tc.id})
			_, err = h.db.ExecContext(h.ctx, `UPDATE subagent_rounds SET from_message_id =
				(SELECT MAX(id) FROM messages WHERE session_id = ?) WHERE child_id = ?`, root, describedChild)
			require.NoError(t, err)

			assert.Equal(t, tc.want, h.subagentOf(root, describedChild).Description)
		})
	}

	for i, text := range texts {
		var stored string

		require.NoError(
			t,
			h.db.QueryRowContext(h.ctx, "SELECT content FROM messages WHERE session_id = ? AND content = ?", child, text).
				Scan(&stored),
		)
		assert.Equal(t, texts[i], stored)
	}
}

func TestBackgroundProcessOutput_NeverShowsPartOfASecret(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	secret := "PRIVATE_PROCESS_VALUE"
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	raw := "before " + secret + " middle " + secret + " after"
	process := seedReadableProcess(t, h, root, root, "masked-output", "call", []byte(raw))
	control := toolCallController(t, h)

	for limit := 1; limit <= len(raw)+5; limit++ {
		out, err := control.BackgroundProcessOutput(h.ctx, root, process.ID, limit)
		require.NoError(t, err)
		start := max(0, len(raw)-limit)

		for pos := 0; pos < len(raw); {
			at := strings.Index(raw[pos:], secret)
			if at < 0 {
				break
			}

			at += pos
			if start > at && start < at+len(secret) {
				start = at + len(secret)
			}

			pos = at + len(secret)
		}

		assert.Equal(t, logger.Redact(raw[start:]), string(out.Output), "limit %d", limit)
		assert.Equal(t, int64(start), out.OmittedBytes)
	}
}

func TestBackgroundProcessOutput_ReadErrorsHideThePath(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	process := seedReadableProcess(t, h, root, root, "unreadable", "call", nil)
	moved := filepath.Join(t.TempDir(), "moved")
	require.NoError(t, os.Rename(process.OutputPath, moved))
	require.NoError(t, os.Mkdir(process.OutputPath, 0o700))
	badPath := filepath.Join(process.OutputPath, "child", "output")
	require.NoError(t, os.WriteFile(filepath.Join(process.OutputPath, "child"), []byte("regular file"), 0o600))
	_, err := h.db.ExecContext(
		h.ctx,
		"UPDATE background_processes SET output_path = ? WHERE id = ?",
		badPath,
		process.ID,
	)
	require.NoError(t, err)
	_, err = toolCallController(t, h).BackgroundProcessOutput(h.ctx, root, process.ID, 100)
	require.ErrorContains(t, err, "not a directory")
	assert.NotContains(t, err.Error(), process.OutputPath)
	assert.NotContains(t, err.Error(), badPath)
}
