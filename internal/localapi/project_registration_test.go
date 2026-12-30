package localapi

import (
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
)

func TestCreateProject_WorkDirRegistersTheFolderOverTheAPI(t *testing.T) {
	t.Parallel()
	f, server, _, workDir := newPipelineAPI(t, false)
	client := coagentv1connect.NewDiscoveryServiceClient(server.client(t, "Bearer "+f.tokens["alpha"]))
	response, err := client.CreateProject(t.Context(), &coagentv1.CreateProjectRequest{WorkDir: workDir})
	require.NoError(t, err)
	assert.Equal(t, workDir, response.GetPath())
	assert.Equal(t, filepath.Base(workDir), response.GetName())
	projects, err := f.store.ListProjects(t.Context())
	require.NoError(t, err)
	require.Len(t, projects, 1)
	assert.Equal(t, workDir, projects[0].WorkDir)
	assert.Zero(t, f.backend.creates)
}

func TestCreateProject_RelativeWorkDirIsInvalidArgumentOverTheAPI(t *testing.T) {
	t.Parallel()
	f, server, _, _ := newPipelineAPI(t, false)
	client := coagentv1connect.NewDiscoveryServiceClient(server.client(t, "Bearer "+f.tokens["alpha"]))
	_, err := client.CreateProject(t.Context(), &coagentv1.CreateProjectRequest{WorkDir: "."})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.Equal(t, "work_dir must be an absolute path", refusalMessage(t, err))
	projects, err := f.store.ListProjects(t.Context())
	require.NoError(t, err)
	assert.Empty(t, projects)
}
