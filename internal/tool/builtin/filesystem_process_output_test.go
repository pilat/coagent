package builtin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
)

func TestFilesystemTools_ProcessOutputOverridesDeny(t *testing.T) {
	t.Setenv("SHELL", "/bin/false")
	t.Setenv("HOME", t.TempDir())
	home, err := coagenthome.Dir()
	require.NoError(t, err)
	outputRoot, err := coagenthome.ProcessProjectDir(1)
	require.NoError(t, err)
	service, db := newTestProcessServiceAt(t, filepath.Dir(outputRoot))
	_, err = db.Exec(`INSERT INTO sessions (id, project_id, parent_id, root_id, model, agent_type)
		VALUES (2, 1, 1, 1, 'm', 'general')`)
	require.NoError(t, err)
	assert.NoDirExists(t, outputRoot)
	tree := configuredStackTree(t, t.TempDir(), sandboxpolicy.Request{
		GlobalRules:  []sandboxpolicy.Rule{{Deny: home}},
		ProjectRules: []sandboxpolicy.Rule{{Allow: outputRoot, Mode: sandboxpolicy.ModeReadWrite}, {Deny: outputRoot}},
	})
	stacks := make([]*Stack, 0, 2)
	for _, sessionID := range []int64{1, 2} {
		stack, err := BuildStack(t.Context(), StackConfig{
			Tree:          tree,
			ProjectID:     1,
			SessionID:     sessionID,
			RootSessionID: 1,
			Processes:     service.forSession(sessionID),
			Loader:        loader.New(),
			Todo:          todo.New(),
		})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, stack.Close()) })
		stacks = append(stacks, stack)
	}
	assert.DirExists(t, outputRoot)

	for i, stack := range stacks {
		result, err := stack.Registry.Get("bash").Execute(tool.WithCallID(t.Context(), fmt.Sprintf("output-%d", i)),
			marshalToolParams(t, bashParams{Command: "printf 'process-output\n'", Background: true}))
		require.NoError(t, err)
		processID, ok := result.Metadata[metaKeyProcessID].(string)
		require.True(t, ok)
		var record sessionwire.Process
		require.Eventually(t, func() bool {
			var readErr error
			record, readErr = service.Store().GetProcess(t.Context(), processID)
			return readErr == nil && record.State.Terminal()
		}, 5*time.Second, 10*time.Millisecond)
		require.Equal(t, sessionwire.ProcessStateCompleted, record.State)
		for _, reader := range stacks {
			for _, toolID := range []string{"read", "tail"} {
				result, err := reader.Registry.Get(toolID).
					Execute(t.Context(), marshalToolParams(t, readParams{FilePath: record.OutputPath}))
				require.NoError(t, err, toolID)
				assert.Contains(t, result.Output, "process-output", toolID)
			}
			_, err = reader.access.OpenFile(record.OutputPath, os.O_WRONLY|os.O_TRUNC, 0o600)
			require.Error(t, err)
		}
	}

	for _, path := range []string{filepath.Join(home, "secrets"), filepath.Join(filepath.Dir(outputRoot), "project-2", "output")} {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte("hidden"), 0o600))
		_, err := stacks[0].access.Open(path)
		require.Error(t, err)
	}
}

func marshalToolParams(t *testing.T, params any) json.RawMessage {
	t.Helper()

	data, err := json.Marshal(params)
	require.NoError(t, err)

	return data
}
