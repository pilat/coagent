package builtin

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipelinetext"
	"github.com/pilat/coagent/internal/projectchat"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/tool"
)

type fakeProjectHost struct {
	ProjectHost
	save projectchat.Save
}

func (h *fakeProjectHost) SavePipeline(_ context.Context, _ int64, save projectchat.Save) (string, error) {
	h.save = save
	return "saved", nil
}

func (*fakeProjectHost) ReadRun(context.Context, int64, int64, string, int) (string, error) {
	return "written by a program", nil
}

func TestSavePipeline_ExampleIsAPipeline(t *testing.T) {
	t.Parallel()
	definition, err := pipelinetext.ParseDocument([]byte(savePipelineExample))
	require.NoError(t, err)
	assert.Empty(t, pipeline.Validate(definition, func(string, string) error { return nil },
		func(string) error { return nil }, schedule.Check))
}

func TestProjectTools_CheckTheirArguments(t *testing.T) {
	t.Parallel()
	host := &fakeProjectHost{}
	tools := make(map[string]tool.Tool)
	for _, candidate := range NewProjectTools(host, 7) {
		var schema map[string]any
		require.NoError(t, json.Unmarshal(candidate.Parameters(), &schema), candidate.ID())
		tools[candidate.ID()] = candidate
	}
	require.Len(t, tools, 8)

	for id, want := range map[string]string{
		projectchat.IDReadPipeline: "pipeline is required", projectchat.IDSavePipeline: "document is required",
		projectchat.IDReadRun: "run_id is required", projectchat.IDStartRun: "pipeline is required",
		projectchat.IDStopRun: "run_id is required", projectchat.IDSendToBlock: "session_id is required",
	} {
		_, err := tools[id].Execute(t.Context(), json.RawMessage(`{}`))
		require.EqualError(t, err, want, id)
	}
	_, err := tools[projectchat.IDSendToBlock].Execute(t.Context(), json.RawMessage(`{"session_id":3,"message":" "}`))
	require.EqualError(t, err, "message is required")

	result, err := tools[projectchat.IDSavePipeline].Execute(t.Context(),
		json.RawMessage(`{"pipeline_id":8,"revision":4,"document":{"name":"Ship"}}`))
	require.NoError(t, err)
	assert.False(t, result.Untrusted)
	assert.Equal(t, projectchat.Save{PipelineID: 8, Revision: 4, Document: []byte(`{"name":"Ship"}`)}, host.save)

	_, err = tools[projectchat.IDSavePipeline].Execute(t.Context(),
		json.RawMessage(`{"pipeline_id":"Ship","revision":4,"document":{"name":"Ship"}}`))
	require.ErrorContains(t, err, "invalid parameters")

	result, err = tools[projectchat.IDReadRun].Execute(t.Context(), json.RawMessage(`{"run_id":3}`))
	require.NoError(t, err)
	assert.True(t, result.Untrusted)
	for id, candidate := range tools {
		_, untrusted := candidate.(tool.UntrustedSource)
		assert.Equal(t, id == projectchat.IDReadRun || id == projectchat.IDListRuns, untrusted, id)
	}
}
