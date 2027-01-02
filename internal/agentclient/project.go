package agentclient

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/projectchat"
)

// ListPipelines leaves the check that the caller is a project's chat to the server, as every call here does.
func (c *Client) ListPipelines(ctx context.Context, callerID int64) (string, error) {
	response, err := c.project.ListPipelines(ctx, &agentv1.ListPipelinesRequest{SessionId: callerID})

	return response.GetText(), restoreError(err)
}

// ReadPipeline returns the document of one pipeline by its name.
func (c *Client) ReadPipeline(ctx context.Context, callerID int64, pipeline string) (string, error) {
	response, err := c.project.ReadPipeline(ctx, &agentv1.ReadPipelineRequest{SessionId: callerID, Pipeline: pipeline})

	return response.GetText(), restoreError(err)
}

// SavePipeline hands the document on unread.
func (c *Client) SavePipeline(ctx context.Context, callerID int64, save projectchat.Save) (string, error) {
	response, err := c.project.SavePipeline(ctx, &agentv1.SavePipelineRequest{
		SessionId: callerID, PipelineId: save.PipelineID, Revision: save.Revision, Document: save.Document,
	})

	return response.GetText(), restoreError(err)
}

// ListRuns returns the newest runs that fit the pipeline and the state.
func (c *Client) ListRuns(ctx context.Context, callerID int64, pipeline, state string) (string, error) {
	response, err := c.project.ListRuns(ctx, &agentv1.ListRunsRequest{
		SessionId: callerID, Pipeline: pipeline, State: state,
	})

	return response.GetText(), restoreError(err)
}

// ReadRun returns how one run stands, with the output of the block when it names one.
func (c *Client) ReadRun(ctx context.Context, callerID, runID int64, block string, item int) (string, error) {
	response, err := c.project.ReadRun(ctx, &agentv1.ReadRunRequest{
		SessionId: callerID, RunId: runID, Block: block, Item: int32(item),
	})

	return response.GetText(), restoreError(err)
}

// StartRun launches a pipeline by its name.
func (c *Client) StartRun(
	ctx context.Context, callerID int64, pipeline string, inputs map[string]string,
) (string, error) {
	response, err := c.project.StartRun(ctx, &agentv1.StartRunRequest{
		SessionId: callerID, Pipeline: pipeline, Inputs: inputs,
	})

	return response.GetText(), restoreError(err)
}

// StopRun ends a run of the project.
func (c *Client) StopRun(ctx context.Context, callerID, runID int64) (string, error) {
	response, err := c.project.StopRun(ctx, &agentv1.StopRunRequest{SessionId: callerID, RunId: runID})

	return response.GetText(), restoreError(err)
}

// SendToBlock queues plain text for a session of the project.
func (c *Client) SendToBlock(ctx context.Context, callerID, sessionID int64, message string) (string, error) {
	response, err := c.project.SendToBlock(ctx, &agentv1.SendToBlockRequest{
		SessionId: callerID, TargetSessionId: sessionID, Message: message,
	})

	return response.GetText(), restoreError(err)
}
