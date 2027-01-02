package localapi

import (
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/managercontrol"
)

func TestConfigurationService_UnreadableFilesAreUnavailableForEveryAct(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"configuration", "secrets", "invalid secrets syntax"} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			secrets := filepath.Join(dir, "secrets")
			document := []byte("box:\n  image: team/box\n")
			revision := config.RevisionOf(document)
			require.NoError(t, os.WriteFile(path, document, 0o600))
			applier := configapply.New(configops.New(path, secrets), nil, nil)
			require.NoError(t, applier.Booted(revision, false))
			factory := managercontrol.New(&apiBackend{}, nil, nil, nil, nil, nil, nil, applier, nil)
			transport, err := NewInProcess(t.Context(), factory).Transport("operator")
			require.NoError(t, err)
			client := coagentv1connect.NewConfigurationServiceClient(connect.NewClient(transport))
			unreadable := secrets
			if file == "configuration" {
				require.NoError(t, os.Rename(path, path+".kept"))
				unreadable = path
			}
			code := connect.CodeUnavailable
			if file == "invalid secrets syntax" {
				require.NoError(t, os.WriteFile(secrets, []byte("ENTRY='\n"), 0o600))
				current, err := client.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
				require.NoError(t, err)
				assert.Equal(t, revision, current.GetRevision())
				assert.Nil(t, current.GetSaved())
				assert.Equal(
					t,
					"the secrets file is not valid (dotenv syntax); correct it on the server",
					current.GetProblem(),
				)
				require.NotNil(t, current.GetInUse())
				assert.Equal(t, "team/box", current.GetInUse().GetDefaultBoxImage())
				assert.Empty(t, current.GetPending())
				assert.Empty(t, current.GetSecretNames())
				assert.False(t, current.GetRestartPending())
				code = connect.CodeFailedPrecondition
			} else {
				require.NoError(t, os.Mkdir(unreadable, 0o700))
			}
			calls := map[string]func() error{
				"provider models": func() error {
					_, err := client.ListProviderModels(t.Context(), &coagentv1.ListProviderModelsRequest{
						Provider: &coagentv1.Provider{Name: "main", Driver: "openai"},
					})
					return err
				},
				"read": func() error {
					_, err := client.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
					return err
				},
				"change": func() error {
					_, err := client.ChangeConfiguration(t.Context(), &coagentv1.ChangeConfigurationRequest{
						Revision: revision,
						Change: &coagentv1.ChangeConfigurationRequest_DefaultBoxImage{
							DefaultBoxImage: "team/box:next",
						},
					})
					return err
				},
				"apply": func() error {
					_, err := client.ApplyConfiguration(
						t.Context(),
						&coagentv1.ApplyConfigurationRequest{Revision: revision},
					)
					return err
				},
				"discard": func() error {
					_, err := client.DiscardConfiguration(
						t.Context(),
						&coagentv1.DiscardConfigurationRequest{Revision: revision},
					)
					return err
				},
			}
			if file == "invalid secrets syntax" {
				delete(calls, "read")
			}
			for name, call := range calls {
				t.Run(name, func(t *testing.T) {
					err := call()
					require.Error(t, err)
					assert.Equal(t, code, connect.CodeOf(err), err)
					if file == "invalid secrets syntax" {
						assert.Equal(
							t,
							"the secrets file is not valid (dotenv syntax); correct it on the server",
							refusalMessage(t, err),
						)
					}
				})
			}
		})
	}
}
