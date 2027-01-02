package localapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/managercontrol"
	"github.com/pilat/coagent/internal/managerdiscovery"
)

type settingsEnvironment struct {
	environment.Service
	project int64
	image   string
}

func TestConfigurationReads_ReturnSettingsAsWritten(t *testing.T) {
	for _, kind := range []string{"image", "host", "name"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			value := strings.Repeat("written", 3)
			configuration, discovery := writtenSettingsClients(
				t,
				kind,
				value,
				filepath.Join(t.TempDir(), "config.yaml"),
			)
			current, err := configuration.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
			require.NoError(t, err)
			for _, settings := range []*coagentv1.Configuration{current.GetSaved(), current.GetInUse()} {
				require.NotNil(t, settings)
				switch kind {
				case "image":
					assert.Equal(t, "team/box:"+value, settings.GetDefaultBoxImage())
				case "host":
					require.Len(t, settings.GetBoxSecrets(), 1)
					assert.Equal(t, []string{value + ".example.com"}, settings.GetBoxSecrets()[0].GetHosts())
				case "name":
					require.Len(t, settings.GetBoxSecrets(), 1)
					assert.Equal(t, "ENTRY_"+value, settings.GetBoxSecrets()[0].GetName())
				}
			}
			if kind == "image" {
				listed, err := discovery.ListBoxes(t.Context(), &coagentv1.ListBoxesRequest{})
				require.NoError(t, err)
				assert.Equal(t, "team/box:"+value, listed.GetDefaultBoxImage())
				require.Len(t, listed.GetBoxes(), 1)
				assert.Equal(t, "team/box:"+value, listed.GetBoxes()[0].GetImage())
			} else {
				listed, err := discovery.ListSecrets(t.Context(), &coagentv1.ListSecretsRequest{})
				require.NoError(t, err)
				require.Len(t, listed.GetSecrets(), 1)
				if kind == "name" {
					assert.Equal(t, "ENTRY_"+value, listed.GetSecrets()[0].GetName())
					assert.Contains(t, current.GetSecretNames(), "ENTRY_"+value)
				} else {
					assert.Equal(t, []string{value + ".example.com"}, listed.GetSecrets()[0].GetHosts())
				}
			}
		})
	}
}

func TestConfigurationCalls_PassRefusalTextThroughTheExistingMask(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	path := filepath.Join(t.TempDir(), "config.yaml")
	value := strings.Repeat("registered", 3)
	document := []byte("providers:\n  main:\n    driver: " + value + "\n")
	require.NoError(t, os.WriteFile(path, document, 0o600))
	applier := configapply.New(configops.New(path, path+".secrets"), []string{value}, nil)
	factory := managercontrol.New(f.backend, f.store, nil, nil, nil, nil, f.bus, applier, nil)
	transport, err := NewInProcess(t.Context(), factory).Transport("operator")
	require.NoError(t, err)
	client := coagentv1connect.NewConfigurationServiceClient(connect.NewClient(transport))
	current, err := client.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	assert.Contains(t, current.GetProblem(), "[REDACTED]")
	assert.NotContains(t, current.GetProblem(), value)
	_, err = client.ChangeConfiguration(t.Context(), &coagentv1.ChangeConfigurationRequest{
		Revision: current.GetRevision(),
		Change:   &coagentv1.ChangeConfigurationRequest_DefaultBoxImage{DefaultBoxImage: "team/box:next"},
	})
	require.Error(t, err)
	assert.Contains(t, refusalMessage(t, err), "[REDACTED]")
	assert.NotContains(t, refusalMessage(t, err), value)
}

func TestConfigurationWrites_DoNotRepeatCallerText(t *testing.T) {
	t.Parallel()
	value := strings.Repeat("written", 3)
	client, _ := writtenSettingsClients(t, "host", value, filepath.Join(t.TempDir(), "config.yaml"))
	current, err := client.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	var reasons []string
	for _, name := range []string{value + "_guess", strings.Repeat("other", 3)} {
		_, err := client.ChangeConfiguration(t.Context(), &coagentv1.ChangeConfigurationRequest{
			Revision: current.GetRevision(),
			Change:   &coagentv1.ChangeConfigurationRequest_RemoveBoxSecret{RemoveBoxSecret: name},
		})
		require.Error(t, err)
		reason := refusalMessage(t, err)
		assert.NotContains(t, reason, name)
		reasons = append(reasons, reason)
	}
	assert.Equal(t, reasons[0], reasons[1])
}

func TestConfigurationWrites_AnSSHNameWaitsUntilItIsTakenBack(t *testing.T) {
	t.Parallel()
	const name = "nas.example.org"
	client, _ := writtenSettingsClients(t, "image", "current", filepath.Join(t.TempDir(), "config.yaml"))
	ctx := t.Context()
	current, err := client.GetConfiguration(ctx, &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)

	_, err = client.ChangeConfiguration(ctx, &coagentv1.ChangeConfigurationRequest{
		Revision: current.GetRevision(),
		Change:   &coagentv1.ChangeConfigurationRequest_AddBoxSshName{AddBoxSshName: name},
	})
	require.NoError(t, err)
	current, err = client.GetConfiguration(ctx, &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	require.NotNil(t, current.GetInUse())
	assert.Equal(t, []string{name}, current.GetSaved().GetBoxSshNames())
	assert.Empty(t, current.GetInUse().GetBoxSshNames())
	assert.True(t, current.GetRestartPending())
	require.Len(t, current.GetPending(), 1)
	difference := current.GetPending()[0]
	assert.Equal(t, coagentv1.ConfigurationDifference_KIND_BOX_SSH_NAME, difference.GetKind())
	assert.Equal(t, coagentv1.ConfigurationDifference_CHANGE_ADDED, difference.GetChange())
	assert.Equal(t, name, difference.GetName())

	_, err = client.ChangeConfiguration(ctx, &coagentv1.ChangeConfigurationRequest{
		Revision: current.GetRevision(),
		Change:   &coagentv1.ChangeConfigurationRequest_RemoveBoxSshName{RemoveBoxSshName: name},
	})
	require.NoError(t, err)
	current, err = client.GetConfiguration(ctx, &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	require.NotNil(t, current.GetSaved())
	assert.Empty(t, current.GetSaved().GetBoxSshNames())
	assert.Empty(t, current.GetPending())
	assert.False(t, current.GetRestartPending())
}

func (e settingsEnvironment) ListBoxes(context.Context) ([]environment.BoxState, error) {
	return []environment.BoxState{{ProjectID: e.project, Image: e.image}}, nil
}

func writtenSettingsClients(
	t *testing.T,
	kind, value, path string,
) (coagentv1connect.ConfigurationServiceClient, coagentv1connect.DiscoveryServiceClient) {
	t.Helper()
	f := newAPIFixture(t)
	image := "team/box:current"
	name := "ALLOWED"
	host := "api.example.com"
	switch kind {
	case "image":
		image = "team/box:" + value
	case "host":
		host = value + ".example.com"
	case "name":
		name = "ENTRY_" + value
	}

	document := []byte("box:\n  image: " + image + "\n  secrets:\n    " + name + ": [" + host + "]\n")
	secrets := filepath.Join(filepath.Dir(path), "secrets")
	require.NoError(t, os.WriteFile(path, document, 0o600))
	require.NoError(
		t,
		os.WriteFile(secrets, []byte("CREDENTIAL="+value+"\n"+name+"="+strings.Repeat("allowed", 3)+"\n"), 0o600),
	)
	unified, err := config.ParseUnifiedConfig(document)
	require.NoError(t, err)
	project, err := f.store.GetOrCreateProject(t.Context(), t.TempDir())
	require.NoError(t, err)
	environments := settingsEnvironment{Service: environment.New(nil, nil), project: project, image: image}
	applier := configapply.New(configops.New(path, secrets), nil, nil)
	require.NoError(t, applier.Booted(config.RevisionOf(document), false))
	discovery := managerdiscovery.New(f.store, environments, &config.Config{UnifiedConfig: unified})
	factory := managercontrol.New(f.backend, f.store, nil, nil, environments, discovery, f.bus, applier, nil)
	transport, err := NewInProcess(t.Context(), factory).Transport("operator")
	require.NoError(t, err)
	client := connect.NewClient(transport)
	return coagentv1connect.NewConfigurationServiceClient(client), coagentv1connect.NewDiscoveryServiceClient(client)
}
