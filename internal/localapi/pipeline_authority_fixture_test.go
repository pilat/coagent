package localapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
)

type pipelineAuthority struct {
	operator coagentv1connect.PipelineServiceClient
	app      coagentv1connect.PipelineServiceClient
	first    *coagentv1.Pipeline
	second   *coagentv1.Pipeline
}

func newPipelineAuthority(t *testing.T, scoped bool) pipelineAuthority {
	t.Helper()
	f := newAPIFixture(t)
	inside, outside := t.TempDir(), t.TempDir()

	for _, workDir := range []string{inside, outside} {
		_, err := f.store.GetOrCreateProject(t.Context(), workDir)
		require.NoError(t, err)
	}

	var scope []string
	if scoped {
		scope = []string{inside}
	}

	f.entries[1].Control = f.factory.ForApp("beta", scope)
	server := f.start(t)
	operator := coagentv1connect.NewPipelineServiceClient(server.client(t, "Bearer "+f.tokens["alpha"]))

	return pipelineAuthority{
		operator: operator,
		app:      coagentv1connect.NewPipelineServiceClient(server.client(t, "Bearer "+f.tokens["beta"])),
		first:    saveAPIPipeline(t, operator, inside),
		second:   saveAPIPipeline(t, operator, outside),
	}
}

func assertPipelineScope(t *testing.T, authority pipelineAuthority, scoped bool) {
	t.Helper()
	inside, outside := authority.first.GetWorkDir(), authority.second.GetWorkDir()

	for _, workDir := range []string{"", inside, outside} {
		listed, err := authority.app.ListPipelines(t.Context(), &coagentv1.ListPipelinesRequest{WorkDir: workDir})
		require.NoError(t, err)
		var want []int64

		if workDir == "" || workDir == inside {
			want = append(want, authority.first.GetId())
		}

		if !scoped && (workDir == "" || workDir == outside) {
			want = append(want, authority.second.GetId())
		}

		var ids []int64

		for _, definition := range listed.GetPipelines() {
			ids = append(ids, definition.GetId())
		}

		assert.Equal(t, want, ids, "work_dir %q", workDir)
	}
}

func assertPipelineWritesRefused(t *testing.T, authority pipelineAuthority) {
	t.Helper()

	for _, definition := range []*coagentv1.Pipeline{authority.first, authority.second} {
		_, err := authority.app.SavePipeline(t.Context(), &coagentv1.SavePipelineRequest{
			WorkDir: definition.GetWorkDir(), Pipeline: definition,
		})
		require.Error(t, err)
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		assert.Equal(t, "an app cannot change pipelines", refusalMessage(t, err))
		_, err = authority.app.RemovePipeline(
			t.Context(),
			&coagentv1.RemovePipelineRequest{PipelineId: definition.GetId()},
		)
		require.Error(t, err)
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		assert.Equal(t, "an app cannot remove pipelines", refusalMessage(t, err))
	}
}

func assertPipelineDocumentsUnchanged(t *testing.T, authority pipelineAuthority) {
	t.Helper()
	listed, err := authority.operator.ListPipelines(t.Context(), &coagentv1.ListPipelinesRequest{})
	require.NoError(t, err)
	require.Len(t, listed.GetPipelines(), 2, "refused writes keep both documents")
	assert.True(t, proto.Equal(authority.first, listed.GetPipelines()[0]))
	assert.True(t, proto.Equal(authority.second, listed.GetPipelines()[1]))
}

func sentPipelineDocument() *coagentv1.Pipeline {
	sent := pipelineRow(fullPipeline())
	sent.Id, sent.Revision = 0, 0
	sent.WorkDir = "/ignored"
	sent.UpdatedAt = timestamppb.New(time.Unix(1, 0))
	sent.Blocks[0].RunningModel, sent.Blocks[0].RunningEffort = "ignored", "ignored"
	sent.Blocks[0].Ai.Instructions = strings.Repeat("written", 4) + " {{input.task}} $(exit 7) <script>text</script>"

	return sent
}

func assertPipelineDocumentJSON(t *testing.T, f *apiFixture, sent *coagentv1.Pipeline, id int64) {
	t.Helper()
	want, err := json.Marshal(sentPipeline(sent))
	require.NoError(t, err)
	var stored string

	require.NoError(
		t,
		f.db.QueryRowContext(t.Context(), `SELECT definition FROM pipelines WHERE id = ?`, id).Scan(&stored),
	)
	assert.JSONEq(t, string(want), stored)
}
