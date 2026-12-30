//go:build integration && linux

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/coagenthome"
)

func (w *walkState) boxesAndSecrets(t *testing.T) {
	t.Helper()
	f := w.fixture
	discovery := coagentv1connect.NewDiscoveryServiceClient(f.client)

	projects, err := discovery.ListProjects(t.Context(), &coagentv1.ListProjectsRequest{})
	require.NoError(t, err)
	var project *coagentv1.Project
	for _, entry := range projects.GetProjects() {
		if entry.GetWorkDir() == f.project {
			project = entry
		}
	}
	require.NotNil(t, project)
	require.NotEmpty(t, project.GetPipeline().GetBlocks())
	require.Equal(t, "vendor/kept", project.GetPipeline().GetBlocks()[0].GetModel())

	boxes, err := discovery.ListBoxes(t.Context(), &coagentv1.ListBoxesRequest{})
	require.NoError(t, err)
	require.Equal(t, "buildpack-deps:noble-scm", boxes.GetNewBoxImage())
	require.Len(t, boxes.GetBoxes(), 1)
	require.Equal(t, f.project, boxes.GetBoxes()[0].GetWorkDir())
	require.Equal(t, "buildpack-deps:noble-scm", boxes.GetBoxes()[0].GetImage())

	secrets, err := discovery.ListSecrets(t.Context(), &coagentv1.ListSecretsRequest{})
	require.NoError(t, err)
	require.Len(t, secrets.GetSecrets(), 1)
	require.Equal(t, "WALK_TOKEN", secrets.GetSecrets()[0].GetName())
	require.Equal(t, []string{"example.com"}, secrets.GetSecrets()[0].GetHosts())

	contents, err := os.ReadFile(filepath.Join(f.home, coagenthome.DirName, coagenthome.SecretsFileName))
	require.NoError(t, err)
	require.Contains(t, string(contents), "WALK_TOKEN="+w.provider.value+"\n")
	answers := protojson.Format(secrets) + protojson.Format(boxes) + protojson.Format(projects)
	answers += w.savedSecretHosts(t)
	require.Contains(t, answers, "WALK_TOKEN")
	require.NotContains(t, answers, w.provider.value)
	f.logs.mu.Lock()
	logs := f.logs.buffer.String()
	f.logs.mu.Unlock()
	require.Contains(t, logs, "config loaded")
	require.NotContains(t, logs, w.provider.value)
}

func (w *walkState) savedSecretHosts(t *testing.T) string {
	t.Helper()
	f := w.fixture
	path := filepath.Join(f.home, coagenthome.DirName, coagenthome.ConfigFileName)
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	configuration := coagentv1connect.NewConfigurationServiceClient(f.client)
	before, err := configuration.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	require.False(t, before.GetRestartPending())
	saved, err := configuration.ChangeConfiguration(t.Context(), &coagentv1.ChangeConfigurationRequest{
		Revision: before.GetRevision(),
		Change: &coagentv1.ChangeConfigurationRequest_PutBoxSecret{PutBoxSecret: &coagentv1.Secret{
			Name:  "WALK_TOKEN",
			Hosts: []string{"example.com", "api.example.com"},
		}},
	})
	require.NoError(t, err)
	require.NotEqual(t, before.GetRevision(), saved.GetRevision())
	pending, err := configuration.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	require.Equal(t, saved.GetRevision(), pending.GetRevision())
	assertWalkSecretHosts(t, pending)
	discarded, err := configuration.DiscardConfiguration(t.Context(), &coagentv1.DiscardConfigurationRequest{
		Revision: pending.GetRevision(),
	})
	require.NoError(t, err)
	after, err := configuration.GetConfiguration(t.Context(), &coagentv1.GetConfigurationRequest{})
	require.NoError(t, err)
	require.Equal(t, discarded.GetRevision(), after.GetRevision())
	require.Equal(t, before.GetRevision(), after.GetRevision())
	require.False(t, after.GetRestartPending())
	require.Empty(t, after.GetPending())
	restored, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, original, restored)
	return protojson.Format(before) + protojson.Format(saved) + protojson.Format(pending) +
		protojson.Format(discarded) + protojson.Format(after)
}

func assertWalkSecretHosts(t *testing.T, pending *coagentv1.GetConfigurationResponse) {
	t.Helper()
	require.True(t, pending.GetRestartPending())
	require.Len(t, pending.GetPending(), 1)
	difference := pending.GetPending()[0]
	require.Equal(t, coagentv1.ConfigurationDifference_KIND_BOX_SECRET, difference.GetKind())
	require.Equal(t, "WALK_TOKEN", difference.GetName())
	require.Equal(t, coagentv1.ConfigurationDifference_CHANGE_CHANGED, difference.GetChange())
	require.NotNil(t, pending.GetSaved())
	require.Len(t, pending.GetSaved().GetBoxSecrets(), 1)
	require.Equal(t, "WALK_TOKEN", pending.GetSaved().GetBoxSecrets()[0].GetName())
	require.Equal(t, []string{"example.com", "api.example.com"}, pending.GetSaved().GetBoxSecrets()[0].GetHosts())
	require.NotNil(t, pending.GetInUse())
	require.Len(t, pending.GetInUse().GetBoxSecrets(), 1)
	require.Equal(t, "WALK_TOKEN", pending.GetInUse().GetBoxSecrets()[0].GetName())
	require.Equal(t, []string{"example.com"}, pending.GetInUse().GetBoxSecrets()[0].GetHosts())
}
