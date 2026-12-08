package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
)

func TestAppSend_NamesOnlyUploadedFiles(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	id := h.createRoot(map[string]any{controllerapi.SessionAttributeSpawnedByApp: "bot"})
	outside := filepath.Join(t.TempDir(), "outside.txt")

	require.NoError(t, os.WriteFile(outside, []byte("private"), 0o600))

	path, err := h.mgr.SaveInputFile(h.ctx, id, "report.txt", []byte("report"))

	require.NoError(t, err)

	link := filepath.Join(filepath.Dir(path), "outside-link")

	require.NoError(t, os.Symlink(outside, link))

	for _, path := range []string{outside, filepath.Join(t.TempDir(), "missing"), link, filepath.Join(filepath.Dir(path), "missing")} {
		_, err := h.mgr.SendForApp(h.ctx, "bot", id, "review", "", []string{path})

		require.EqualError(
			t,
			err,
			"an app may name only files uploaded to this session's project with UploadFile",
			path,
		)
	}

	refused, _, err := h.store.SessionInputs(h.ctx, id, 0, 10)

	require.NoError(t, err)
	require.Empty(t, refused, "refused paths must enqueue nothing")

	_, err = h.mgr.SendForApp(h.ctx, "bot", id, "", "file", []string{path})

	require.NoError(t, err)

	input, err := h.store.PeekPending(h.ctx, id)

	require.NoError(t, err)
	assert.Equal(t, sessionstore.InputSourceAgent, input.Source)
	assert.Equal(t, "The program attached a file:\n- name: report.txt\n- size: 6B\n- path: "+path, input.RawContent)
	assert.Equal(t, "report.txt", h.session(id).Attributes[controllerapi.SessionAttributeTitle])

	inputs, more, err := h.store.SessionInputs(h.ctx, id, 0, 10)

	require.NoError(t, err)
	assert.False(t, more)
	require.Len(t, inputs, 1)
	assert.Empty(t, inputs[0].Content)
	assert.Equal(t, []sessionstore.File{{Path: path, Size: 6}}, inputs[0].Files)
}

func TestSendInput_CommandsTakeNoFiles(t *testing.T) {
	t.Parallel()

	h := newHarness(t, harnessOptions{respond: trivialRespond})
	id := h.createRoot(nil)

	for _, command := range controllerapi.SessionCommands {
		if !command.ReadOnly && !command.Immediate {
			continue
		}

		t.Run(command.Name, func(t *testing.T) {
			_, err := h.mgr.SendToSessionResolved(h.ctx, id, command.Name, "", []string{"/missing"})

			require.EqualError(t, err, command.Name+" takes no files")

			if command.Arguments {
				_, err = h.mgr.SendToSessionResolved(h.ctx, id, command.Name+" focus", "", []string{"/missing"})

				require.EqualError(t, err, command.Name+" takes no files")
			}
		})
	}

	var count int

	require.NoError(t, h.db.QueryRowContext(h.ctx,
		"SELECT COUNT(*) FROM session_inbox WHERE session_id = ?", id).Scan(&count))
	assert.Zero(t, count)
}

func TestHarnessScenario_InputFileWithASkillCommand(t *testing.T) {
	h := newSkillHarness(t, map[string]string{
		"review": skillDoc("review", "Review a file", "Review $ARGUMENTS."),
	}, plainRespond)
	id := h.send("warm up", nil)

	h.waitAnswer(id, "")

	path, err := h.mgr.SaveInputFile(h.ctx, id, "report.txt", []byte("numbers"))

	require.NoError(t, err)

	_, err = h.mgr.SendToSessionResolved(h.ctx, id, "/skill review the file", "skill-file", []string{path})

	require.NoError(t, err)

	h.waitUntil("file and skill reach the model", func() bool {
		calls := h.recorder.snapshot()

		if len(calls) == 0 {
			return false
		}

		messages := calls[len(calls)-1].msgs

		return hasUserContaining(messages, "<name>review</name>") &&
			hasUserContaining(messages, "The user attached a file:\n- name: report.txt\n- size: 7B\n- path: "+path)
	})

	h.waitAnswer(id, "")
	h.requireInboxDrained(id)
}
