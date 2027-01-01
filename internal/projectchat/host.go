package projectchat

// Tool IDs of the project's chat.
const (
	IDListPipelines = "list_pipelines"
	IDReadPipeline  = "read_pipeline"
	IDSavePipeline  = "save_pipeline"
	IDListRuns      = "list_runs"
	IDReadRun       = "read_run"
	IDStartRun      = "start_run"
	IDStopRun       = "stop_run"
	IDSendToBlock   = "send_to_block"
)

// Save changes PipelineID at the Revision read earlier, or makes a new pipeline when PipelineID is zero.
type Save struct {
	PipelineID int64
	Revision   int64
	Document   []byte
}
