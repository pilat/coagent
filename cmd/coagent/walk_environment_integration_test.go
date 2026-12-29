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
	require.Contains(t, answers, "WALK_TOKEN")
	require.NotContains(t, answers, w.provider.value)
	f.logs.mu.Lock()
	logs := f.logs.buffer.String()
	f.logs.mu.Unlock()
	require.Contains(t, logs, "config loaded")
	require.NotContains(t, logs, w.provider.value)
}
