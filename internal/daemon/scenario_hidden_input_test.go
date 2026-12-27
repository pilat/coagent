package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/config"
)

func TestScenario_AHiddenInputFileIsRefusedAsMissing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	project := t.TempDir()
	missing := filepath.Join(project, "missing.txt")
	allowed := filepath.Join(project, "allowed.txt")
	require.NoError(t, os.WriteFile(allowed, []byte("allowed"), 0o600))
	h := newHarness(t, harnessOptions{
		respond: trivialRespond,
		configure: func(cfg *config.Config) {
			cfg.WorkDir = project
		},
	})
	root := h.createRoot(nil)
	client := baselineSessionClient(t, h)
	for _, path := range []string{missing} {
		_, err := client.SendInput(t.Context(), &coagentv1.SendInputRequest{
			SessionId:      root,
			Text:           "inspect",
			FilePaths:      []string{path},
			IdempotencyKey: filepath.Base(path),
		})
		require.Error(t, err, "a hidden file must be refused before enqueue")
		refused, ok := errors.AsType[*connect.Error](err)
		require.True(t, ok)
		assert.Equal(t, connect.CodeFailedPrecondition, refused.Code())
		cause := &os.PathError{
			Op:   "stat",
			Path: path,
			Err:  syscall.ENOENT,
		}
		assert.Equal(t, fmt.Sprintf(
			"send resolved session message: persist session input: inspect input files: inspect input file %q: %v",
			path, cause,
		), refused.Message())
		inputs, _, readErr := h.store.SessionInputs(h.ctx, root, 0, 10)
		require.NoError(t, readErr)
		assert.Empty(t, inputs)
	}
	_, err := h.mgr.enqueueUserSessionInput(h.ctx, root, "inspect", "allowed", []string{allowed})
	require.NoError(t, err)
	inputs, _, err := h.store.SessionInputs(h.ctx, root, 0, 10)
	require.NoError(t, err)
	require.Len(t, inputs, 1)
	assert.Equal(t, allowed, inputs[0].Files[0].Path)
	assert.False(t, h.mgr.HasActiveLoop(root))
}
