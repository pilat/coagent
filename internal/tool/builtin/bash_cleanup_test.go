package builtin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

func TestBashTool_RetainsForegroundOutputAfterLifecycleCancellation(t *testing.T) {
	tests := []struct {
		name   string
		cancel func(context.Context, *testProcessService, int64) error
	}{
		{name: "stop", cancel: func(ctx context.Context, service *testProcessService, owner int64) error {
			err := service.supervisor.CancelSessions(ctx, []int64{owner}, sessionwire.ProcessIntentSessionStopped)

			return err
		}},
		{name: "shutdown", cancel: func(ctx context.Context, service *testProcessService, _ int64) error {
			err := service.supervisor.CancelAll(ctx)

			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := tool.WithCallID(context.Background(), "call_test")
			service, sessionID := newTestProcessService(t)
			bash := newBashToolWithAccess(t.TempDir(), &shellProviderStub{}, service.Processes, nil, nil)
			result := make(chan *tool.Result, 1)
			errs := make(chan error, 1)

			go func() {
				params, _ := json.Marshal(bashParams{
					Command: "printf partial; sleep 30", Timeout: 5000,
				})
				value, err := bash.Execute(ctx, params)
				result <- value
				errs <- err
			}()

			var process sessionwire.Process
			require.Eventually(t, func() bool {
				running, err := service.Store().ListRunning(context.Background())
				if err != nil || len(running) != 1 {
					return false
				}

				process = running[0]

				return true
			}, 5*time.Second, 10*time.Millisecond)

			require.NoError(t, tt.cancel(context.Background(), service, sessionID))
			select {
			case value := <-result:
				require.NoError(t, <-errs)
				require.NotNil(t, value)
				assert.Contains(t, value.Output, "Output file: "+process.OutputPath)
			case <-time.After(5 * time.Second):
				t.Fatal("foreground cancellation did not return")
			}

			_, err := os.Stat(process.OutputPath)
			require.NoError(t, err)
		})
	}
}

func TestBashTool_ReportsRetainedCandidateWhenCleanupFails(t *testing.T) {
	ctx := tool.WithCallID(context.Background(), "call_test")
	outputRoot := t.TempDir()
	service, _ := newTestProcessServiceAt(t, outputRoot)
	name, err := coagenthome.ProcessOutputName(1, 1, "bgp_0_0")
	require.NoError(t, err)
	outputDir := filepath.Dir(filepath.Join(outputRoot, name))
	require.NoError(t, os.MkdirAll(outputDir, 0o700))
	original, err := os.Stat(outputDir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.Chmod(outputDir, original.Mode().Perm())) })
	bash := newBashToolWithAccess(t.TempDir(), &shellProviderStub{}, service.Processes, nil, nil)

	params, _ := json.Marshal(bashParams{Command: "printf retained; chmod 500 " + quoteShell(outputDir)})
	result, err := bash.Execute(ctx, params)
	require.NoError(t, err)
	assert.Contains(t, result.Output, "retained")
	assert.Contains(t, result.Output, "Output file retained after cleanup failure:")
}
