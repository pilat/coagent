package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/localapi"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestSendInput_OperatorNamesAnyFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	dir := t.TempDir()
	text := filepath.Join(dir, "report.txt")
	image := filepath.Join(dir, "image.png")
	require.NoError(t, os.WriteFile(text, []byte("report"), 0o600))
	require.NoError(t, os.WriteFile(image, []byte{0x89, 'P', 'N', 'G'}, 0o600))
	client := baselineSessionClient(t, h)
	_, err := client.SendInput(t.Context(), &coagentv1.SendInputRequest{
		SessionId:      root,
		Text:           "review",
		FilePaths:      []string{text, image},
		IdempotencyKey: "outside-files",
	})
	require.NoError(t, err)
	var raw string
	require.NoError(t, h.db.QueryRowContext(h.ctx,
		"SELECT raw_content FROM session_inbox WHERE session_id = ?", root).Scan(&raw))
	assert.Equal(t, "review\n\nThe user attached 2 files:\n- name: report.txt\n- size: 6B\n- path: "+text+
		"\n\n- name: image.png\n- size: 4B\n- path: "+image+
		"\n\nUse the read tool on an image's path to view it.", raw)
	inputs, more, err := h.store.SessionInputs(h.ctx, root, 0, 10)
	require.NoError(t, err)
	assert.False(t, more)
	require.Len(t, inputs, 1)
	assert.Equal(t, "review", inputs[0].Content)
	assert.Equal(t, []sessionwire.File{
		{
			Path: text,
			Size: 6,
		},
		{
			Path: image,
			Size: 4,
		},
	}, inputs[0].Files)
}

func TestSendInput_RefusesAFileItCannotUse(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	fifo := filepath.Join(dir, "pipe")
	require.NoError(t, unix.Mkfifo(fifo, 0o600))
	control := filepath.Join(dir, "control\nname")
	client := baselineSessionClient(t, h)
	for _, test := range []struct {
		name string
		path string
		text string
	}{
		{
			name: "relative",
			path: "relative.txt",
			text: `input file "relative.txt" is not absolute`,
		},
		{
			name: "missing",
			path: missing,
			text: fmt.Sprintf("inspect input file %q: stat %s: no such file or directory", missing, missing),
		},
		{
			name: "directory",
			path: dir,
			text: fmt.Sprintf("input file %q is not a regular file", dir),
		},
		{
			name: "FIFO",
			path: fifo,
			text: fmt.Sprintf("input file %q is not a regular file", fifo),
		},
		{
			name: "control character",
			path: control,
			text: fmt.Sprintf("input file %q contains a control character", control),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := client.SendInput(t.Context(), &coagentv1.SendInputRequest{
				SessionId:      root,
				Text:           "review",
				FilePaths:      []string{test.path},
				IdempotencyKey: test.name,
			})
			require.Error(t, err)
			refused, ok := errors.AsType[*connect.Error](err)
			require.True(t, ok)
			assert.Equal(t, connect.CodeFailedPrecondition, refused.Code())
			assert.Equal(
				t,
				"send resolved session message: persist session input: inspect input files: "+test.text,
				refused.Message(),
			)
			inputs, _, readErr := h.store.SessionInputs(h.ctx, root, 0, 10)
			require.NoError(t, readErr)
			assert.Empty(t, inputs)
		})
	}
}

func baselineSessionClient(t *testing.T, h *harness) coagentv1connect.SessionServiceClient {
	t.Helper()
	transport, err := localapi.NewInProcess(t.Context(), newTestController(h.mgr)).Transport("alpha")
	require.NoError(t, err)
	return coagentv1connect.NewSessionServiceClient(connect.NewClient(transport))
}
