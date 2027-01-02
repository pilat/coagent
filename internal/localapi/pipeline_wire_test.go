package localapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
)

func TestPipelineService_KeepsEveryConnectionOutcome(t *testing.T) {
	for _, outcome := range []coagentv1.ConnectionOutcome{
		coagentv1.ConnectionOutcome_CONNECTION_OUTCOME_SUCCESS,
		coagentv1.ConnectionOutcome_CONNECTION_OUTCOME_FAILURE,
		coagentv1.ConnectionOutcome_CONNECTION_OUTCOME_ALWAYS,
	} {
		t.Run(outcome.String(), func(t *testing.T) {
			t.Parallel()
			f, server, client, workDir := newPipelineAPI(t, true)
			saved := savePipelineJSON(t, f, server, workDir, outcome.String())
			assert.Equal(t, outcome, saved.GetConnections()[1].GetOn())
			listed, err := client.ListPipelines(t.Context(), &coagentv1.ListPipelinesRequest{WorkDir: workDir})
			require.NoError(t, err)
			require.Len(t, listed.GetPipelines(), 1)
			assert.Equal(t, outcome, listed.GetPipelines()[0].GetConnections()[1].GetOn())
		})
	}
}

func TestPipelineService_KeepsEveryCommandKind(t *testing.T) {
	for _, kind := range []coagentv1.BlockKind{
		coagentv1.BlockKind_BLOCK_KIND_BASH,
		coagentv1.BlockKind_BLOCK_KIND_PYTHON,
		coagentv1.BlockKind_BLOCK_KIND_JAVASCRIPT,
	} {
		t.Run(kind.String(), func(t *testing.T) {
			t.Parallel()
			_, _, client, workDir := newPipelineAPI(t, true)
			script := "{{input.Task}} $(example) `example` 'quoted'\n"
			response, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
				WorkDir: workDir,
				Pipeline: &coagentv1.Pipeline{
					Name:        "Check",
					Blocks:      []*coagentv1.Block{{Name: "Check", Kind: kind, Script: script}},
					Connections: []*coagentv1.Connection{{To: "Check"}},
				},
			})
			require.NoError(t, err)
			require.Empty(t, response.GetProblems())
			require.Len(t, response.GetPipeline().GetBlocks(), 1)
			assert.Equal(t, kind, response.GetPipeline().GetBlocks()[0].GetKind())
			assert.Equal(t, script, response.GetPipeline().GetBlocks()[0].GetScript())
			listed, err := client.ListPipelines(t.Context(), &coagentv1.ListPipelinesRequest{WorkDir: workDir})
			require.NoError(t, err)
			require.Len(t, listed.GetPipelines(), 1)
			assert.Equal(t, kind, listed.GetPipelines()[0].GetBlocks()[0].GetKind())
			assert.Equal(t, script, listed.GetPipelines()[0].GetBlocks()[0].GetScript())
		})
	}
}

func TestPipelineService_KeepsAGroup(t *testing.T) {
	t.Parallel()
	_, _, client, workDir := newPipelineAPI(t, true)
	sent := &coagentv1.Block{Name: "Each", Kind: coagentv1.BlockKind_BLOCK_KIND_GROUP, Group: &coagentv1.GroupSettings{
		ForEach: &coagentv1.ForEach{
			List:   "{{input.todo}}",
			Format: coagentv1.ListFormat_LIST_FORMAT_JSON,
			GoOn:   true,
		},
		Blocks:      []*coagentv1.Block{{Name: "Push", Kind: coagentv1.BlockKind_BLOCK_KIND_BASH, Script: "push"}},
		Connections: []*coagentv1.Connection{{To: "Push", On: coagentv1.ConnectionOutcome_CONNECTION_OUTCOME_SUCCESS}},
	}}
	response, err := client.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
		WorkDir: workDir,
		Pipeline: &coagentv1.Pipeline{
			Name:        "Ship",
			Inputs:      []*coagentv1.PipelineInput{{Name: "todo"}},
			Blocks:      []*coagentv1.Block{sent},
			Connections: []*coagentv1.Connection{{To: "Each"}},
		},
	})
	require.NoError(t, err)
	require.Empty(t, response.GetProblems())
	assert.True(t, proto.Equal(sent, response.GetPipeline().GetBlocks()[0]), response.GetPipeline())
}

func TestPipelineService_UnknownJSONOutcomeReadsAsSuccess(t *testing.T) {
	t.Parallel()
	f, server, _, workDir := newPipelineAPI(t, true)
	saved := savePipelineJSON(t, f, server, workDir, "failure")
	assert.Equal(t, coagentv1.ConnectionOutcome_CONNECTION_OUTCOME_SUCCESS, saved.GetConnections()[1].GetOn())
	var document struct {
		Connections []struct {
			On string `json:"on"`
		} `json:"connections"`
	}
	var stored string
	require.NoError(
		t,
		f.db.QueryRowContext(t.Context(), `SELECT definition FROM pipelines WHERE id = ?`, saved.GetId()).Scan(&stored),
	)
	require.NoError(t, json.Unmarshal([]byte(stored), &document))
	assert.Equal(t, "success", document.Connections[1].On)
}

func newPipelineAPI(
	t *testing.T,
	registered bool,
) (*apiFixture, *apiServer, coagentv1connect.PipelineServiceClient, string) {
	t.Helper()
	f := newAPIFixture(t)
	workDir := t.TempDir()
	if registered {
		_, err := f.store.GetOrCreateProject(t.Context(), workDir)
		require.NoError(t, err)
	}

	server := f.start(t)
	client := coagentv1connect.NewPipelineServiceClient(server.client(t, "Bearer "+f.tokens["alpha"]))
	return f, server, client, workDir
}

func savePipelineJSON(t *testing.T, f *apiFixture, server *apiServer, workDir, outcome string) *coagentv1.Pipeline {
	t.Helper()
	directory, err := json.Marshal(workDir)
	require.NoError(t, err)
	body := fmt.Sprintf(`{"workDir":%s,"pipeline":{"name":"Review","blocks":[
		{"name":"Lint","kind":"BLOCK_KIND_AI","ai":{"message":"Check"}},
		{"name":"Fix","kind":"BLOCK_KIND_AI","ai":{"message":"Repair"}}],
		"connections":[{"to":"Lint"},{"from":"Lint","to":"Fix","on":%q}]}}`, directory, outcome)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://localapi/coagent.v1.PipelineService/SavePipeline", strings.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Connect-Protocol-Version", "1")
	request.Header.Set("Authorization", "Bearer "+f.tokens["alpha"])
	response, err := server.httpClient(t).Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	encoded, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode, string(encoded))
	var saved coagentv1.SavePipelineResponse
	require.NoError(t, protojson.Unmarshal(encoded, &saved))
	require.Empty(t, saved.GetProblems())
	require.NotNil(t, saved.GetPipeline())
	return saved.GetPipeline()
}
