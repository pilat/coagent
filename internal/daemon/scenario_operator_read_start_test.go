package daemon

import (
	"errors"
	"os"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/localapi"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/sessionwire"
)

type refusedReadEnvironment struct {
	environment.Service
	cause error
}

// Sandbox injects start failures before any file request reaches an agent.
func (e refusedReadEnvironment) Sandbox(workDir, repoRoot string) (sessionwire.Sandbox, error) {
	return sessionwire.Sandbox{}, e.cause
}

func TestScenario_AReadWhoseAgentCannotStartIsRefused(t *testing.T) {
	for _, test := range []struct {
		name    string
		cause   error
		missing bool
	}{
		{
			name:  "plain sandbox failure",
			cause: errors.New("sandbox unavailable"),
		},
		{
			name: "missing path sandbox failure",
			cause: &os.PathError{
				Op:   "stat",
				Path: "missing-agent-folder",
				Err:  os.ErrNotExist,
			},
		},
		{
			name:    "sandboxed project directory gone",
			missing: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := operatorReadHarness(t, harnessOptions{configure: func(cfg *config.Config) {
				if test.missing {
					cfg.UnifiedConfig = &config.UnifiedConfig{
						Sandbox: config.SandboxConfig{Enabled: true},
					}
				}
			}})
			root := h.createRoot(nil)
			fixture := seedOperatorReads(t, h, root)
			upload, err := sessionfile.SaveInput(h.projectID, root, "input.txt", []byte("input bytes"))
			require.NoError(t, err)
			if test.missing {
				workDir := h.workDir()
				require.NoError(t, os.Rename(workDir, workDir+".gone"))
				assertMissingProjectInputs(t, h, root, upload.Path, workDir)
				return
			}
			h.mgr.environments = refusedReadEnvironment{
				Service: h.mgr.environments,
				cause:   test.cause,
			}
			want := "start the session's agent: " + test.cause.Error()
			for _, app := range []bool{false, true} {
				role := "operator"
				factory := newTestController(h.mgr)
				if app {
					role = "app"
					factory = appReadControllers{ManagerControllerFactory: factory}
				}
				transport, err := localapi.NewInProcess(t.Context(), factory).Transport("reader")
				require.NoError(t, err)
				client := connect.NewClient(transport)
				sessions := coagentv1connect.NewSessionServiceClient(client)
				outputs := coagentv1connect.NewOutputServiceClient(client)
				assertReadStartRefusal(t, want, func() error {
					_, err := outputs.GetOutputFile(t.Context(), &coagentv1.GetOutputFileRequest{
						SessionId: root,
						OutputId:  fixture.outputID,
						MaxBytes:  100,
					})
					return err
				})
				assertReadStartRefusal(t, want, func() error {
					_, err := sessions.GetBackgroundProcessOutput(
						t.Context(),
						&coagentv1.GetBackgroundProcessOutputRequest{
							SessionId: root,
							ProcessId: fixture.processID,
							MaxBytes:  100,
						},
					)
					return err
				})
				assertReadStartRefusal(t, want, func() error {
					_, err := sessions.UploadFile(t.Context(), &coagentv1.UploadFileRequest{
						SessionId: root,
						Name:      "refused.txt",
						Content:   []byte("refused"),
					})
					return err
				})
				assertReadStartRefusal(t, want, func() error {
					_, err := sessions.SendInput(t.Context(), &coagentv1.SendInputRequest{
						SessionId:      root,
						Text:           "file must be refused",
						FilePaths:      []string{upload.Path},
						IdempotencyKey: "refused-" + role,
					})
					return err
				})
				status, err := sessions.GetSessionStatus(
					t.Context(),
					&coagentv1.GetSessionStatusRequest{SessionId: root},
				)
				require.NoError(t, err)
				assert.Empty(t, status.GetEnvironment().GetBranch())
				inputs, _, err := h.store.SessionInputs(t.Context(), root, 0, 100)
				require.NoError(t, err)
				for _, input := range inputs {
					assert.NotEqual(t, "file must be refused", input.Content)
				}
				_, err = sessions.SendInput(t.Context(), &coagentv1.SendInputRequest{
					SessionId:      root,
					Text:           "accepted without files",
					IdempotencyKey: "without-files-" + role,
				})
				require.NoError(t, err)
			}
		})
	}
}

func assertMissingProjectInputs(t *testing.T, h *harness, root int64, path, workDir string) {
	t.Helper()
	for _, app := range []bool{false, true} {
		client := baselineSessionClient(t, h)
		if app {
			client = operatorReadAppClient(t, h)
		}
		_, err := client.SendInput(t.Context(), &coagentv1.SendInputRequest{
			SessionId:      root,
			Text:           "file must be refused",
			FilePaths:      []string{path},
			IdempotencyKey: "missing-project-input",
		})
		require.Error(t, err)
		refused, ok := errors.AsType[*connect.Error](err)
		require.True(t, ok)
		assert.Equal(t, connect.CodeFailedPrecondition, refused.Code())
		assert.Contains(t, refused.Message(), "resolve project root: canonicalize")
		assert.Contains(t, refused.Message(), workDir)
		assert.Contains(t, refused.Message(), "no such file or directory")
		assert.NotContains(t, refused.Message(), "an app may name only files uploaded")
		inputs, _, readErr := h.store.SessionInputs(t.Context(), root, 0, 100)
		require.NoError(t, readErr)
		assert.Empty(t, inputs)
	}
}

func assertReadStartRefusal(t *testing.T, want string, operation func() error) {
	t.Helper()
	err := operation()
	require.Error(t, err)
	refused, ok := errors.AsType[*connect.Error](err)
	require.True(t, ok)
	assert.Equal(t, connect.CodeFailedPrecondition, refused.Code())
	assert.Contains(t, refused.Message(), want)
	assert.NotContains(t, refused.Message(), "assemble session:")
	assert.NotContains(t, refused.Message(), "no longer on disk")
	assert.NotContains(t, refused.Message(), "an app may name only files uploaded")
}
