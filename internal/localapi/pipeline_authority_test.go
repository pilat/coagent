package localapi

import (
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
)

func TestPipelineService_OperatorsKeepAndRemoveDocuments(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	workDir := t.TempDir()
	_, err := f.store.GetOrCreateProject(t.Context(), workDir)
	require.NoError(t, err)
	server := f.start(t)
	client := coagentv1connect.NewPipelineServiceClient(server.client(t, "Bearer "+f.tokens["alpha"]))
	saved := saveAPIPipeline(t, client, workDir)
	assert.Equal(t, workDir, saved.GetWorkDir())
	assert.Equal(t, int64(1), saved.GetRevision())
	assert.NotZero(t, saved.GetId())
	require.NotNil(t, saved.GetUpdatedAt())
	assert.Equal(t, "m", saved.GetBlocks()[0].GetRunningModel())
	assert.Equal(t, "high", saved.GetBlocks()[0].GetRunningEffort())
	listed, err := client.ListPipelines(t.Context(), &coagentv1.ListPipelinesRequest{WorkDir: workDir})
	require.NoError(t, err)
	require.Len(t, listed.GetPipelines(), 1)
	assert.True(t, proto.Equal(saved, listed.GetPipelines()[0]))
	_, err = client.RemovePipeline(t.Context(), &coagentv1.RemovePipelineRequest{PipelineId: saved.GetId()})
	require.NoError(t, err)
	listed, err = client.ListPipelines(t.Context(), &coagentv1.ListPipelinesRequest{WorkDir: workDir})
	require.NoError(t, err)
	assert.Empty(t, listed.GetPipelines())
	assert.Zero(t, f.backend.creates, "keeping a pipeline starts no session")
}

func TestPipelineService_AppsStayInScopeAndCannotWrite(t *testing.T) {
	for _, test := range []struct {
		name   string
		scoped bool
	}{
		{name: "one project", scoped: true},
		{name: "all projects"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			authority := newPipelineAuthority(t, test.scoped)
			assertPipelineScope(t, authority, test.scoped)
			assertPipelineWritesRefused(t, authority)
			assertPipelineDocumentsUnchanged(t, authority)
		})
	}
}

func TestPipelineService_UnknownTokensStayUnauthenticated(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	server := f.start(t)
	client := coagentv1connect.NewPipelineServiceClient(server.client(t, "Bearer "+strings.Repeat("unknown", 8)))
	for name, call := range map[string]func() error{
		"list": func() error {
			_, err := client.ListPipelines(t.Context(), &coagentv1.ListPipelinesRequest{})
			return err
		},
		"save": func() error {
			_, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
				WorkDir: "/work", Pipeline: pipelineRow(fullPipeline()),
			})
			return err
		},
		"remove": func() error {
			_, err := client.RemovePipeline(t.Context(), &coagentv1.RemovePipelineRequest{PipelineId: 3})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := call()
			require.Error(t, err)
			assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
			assert.Equal(t, "invalid bearer token", refusalMessage(t, err))
		})
	}
}

func TestPipelineService_DocumentsStayDataAcrossAServerRestart(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	workDir := t.TempDir()
	_, err := f.store.GetOrCreateProject(t.Context(), workDir)
	require.NoError(t, err)
	server := f.start(t)
	client := coagentv1connect.NewPipelineServiceClient(server.client(t, "Bearer "+f.tokens["alpha"]))
	sent := sentPipelineDocument()
	response, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{WorkDir: workDir, Pipeline: sent})
	require.NoError(t, err)
	require.Empty(t, response.GetProblems())
	saved := response.GetPipeline()
	require.NotNil(t, saved)
	assert.Equal(t, workDir, saved.GetWorkDir())
	assert.Equal(t, sent.GetImage(), saved.GetImage())
	assert.Equal(t, sent.GetBlocks()[0].GetAi().GetInstructions(), saved.GetBlocks()[0].GetAi().GetInstructions())
	assert.False(t, proto.Equal(sent.GetUpdatedAt(), saved.GetUpdatedAt()))
	assert.Equal(t, "m", saved.GetBlocks()[0].GetRunningModel())
	assert.Equal(t, "high", saved.GetBlocks()[0].GetRunningEffort())
	assertPipelineDocumentJSON(t, f, sent, saved.GetId())
	server.close(t)
	restarted := f.start(t)
	client = coagentv1connect.NewPipelineServiceClient(restarted.client(t, "Bearer "+f.tokens["alpha"]))
	listed, err := client.ListPipelines(t.Context(), &coagentv1.ListPipelinesRequest{WorkDir: workDir})
	require.NoError(t, err)
	require.Len(t, listed.GetPipelines(), 1)
	assert.True(t, proto.Equal(saved, listed.GetPipelines()[0]))
	assert.Zero(t, f.backend.creates, "document fields start no session")
}
