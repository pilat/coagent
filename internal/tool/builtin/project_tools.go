package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/pilat/coagent/internal/projectchat"
	"github.com/pilat/coagent/internal/tool"
)

var (
	_ tool.Tool            = (*projectTool)(nil)
	_ tool.PromptDeclarer  = (*projectTool)(nil)
	_ tool.UntrustedSource = untrustedProjectTool{}
	_ tool.DirectOnly      = untrustedProjectTool{}
	_ tool.DirectOnly      = pipelineDocumentTool{}
)

// ProjectHost returns model-facing text for project tools and enforces the caller's project scope.
type ProjectHost interface {
	ListPipelines(ctx context.Context, callerID int64) (string, error)
	ReadPipeline(ctx context.Context, callerID int64, pipeline string) (string, error)
	SavePipeline(ctx context.Context, callerID int64, save projectchat.Save) (string, error)
	ListRuns(ctx context.Context, callerID int64, pipeline, state string) (string, error)
	ReadRun(ctx context.Context, callerID, runID int64, block string, item int) (string, error)
	StartRun(ctx context.Context, callerID int64, pipeline string, inputs map[string]string) (string, error)
	StopRun(ctx context.Context, callerID, runID int64) (string, error)
	SendToBlock(ctx context.Context, callerID, sessionID int64, message string) (string, error)
}

type projectArguments struct {
	Pipeline   string            `json:"pipeline"`
	PipelineID int64             `json:"pipeline_id"`
	Revision   int64             `json:"revision"`
	Document   json.RawMessage   `json:"document"`
	State      string            `json:"state"`
	RunID      int64             `json:"run_id"`
	Block      string            `json:"block"`
	Item       int               `json:"item"`
	Inputs     map[string]string `json:"inputs"`
	SessionID  int64             `json:"session_id"`
	Message    string            `json:"message"`
}

type projectTool struct {
	id                string
	description       string
	parameters        string
	promptDescription string
	promptOrder       int
	required          func(projectArguments) error
	call              func(context.Context, projectArguments) (string, error)
}

// untrustedProjectTool marks answers that hold what programs, agents and other people's texts have written.
type untrustedProjectTool struct{ *projectTool }

type pipelineDocumentTool struct{ *projectTool }

// NewProjectTools binds the pipelines and runs of a project to its chat; no other session gets them.
func NewProjectTools(host ProjectHost, sessionID int64) []tool.Tool {
	return append(newPipelineTools(host, sessionID), newRunTools(host, sessionID)...)
}

func newPipelineTools(host ProjectHost, sessionID int64) []tool.Tool {
	return []tool.Tool{
		&projectTool{
			id:                projectchat.IDListPipelines,
			description:       listPipelinesDescription,
			parameters:        noParameters,
			promptDescription: "list the pipelines",
			promptOrder:       1,
			required:          requireNothing,
			call: func(ctx context.Context, _ projectArguments) (string, error) {
				return host.ListPipelines(ctx, sessionID)
			},
		},
		pipelineDocumentTool{projectTool: &projectTool{
			id:                projectchat.IDReadPipeline,
			description:       readPipelineDescription,
			parameters:        readPipelineParameters,
			promptDescription: "read a pipeline's document",
			promptOrder:       2,
			required:          requirePipeline,
			call: func(ctx context.Context, args projectArguments) (string, error) {
				return host.ReadPipeline(ctx, sessionID, args.Pipeline)
			},
		}},
		&projectTool{
			id:                projectchat.IDSavePipeline,
			description:       savePipelineDescription,
			parameters:        savePipelineParameters,
			promptDescription: "make or change a pipeline",
			promptOrder:       3,
			required:          requireDocument,
			call: func(ctx context.Context, args projectArguments) (string, error) {
				return host.SavePipeline(ctx, sessionID, projectchat.Save{
					PipelineID: args.PipelineID,
					Revision:   args.Revision,
					Document:   args.Document,
				})
			},
		},
	}
}

func newRunTools(host ProjectHost, sessionID int64) []tool.Tool {
	return []tool.Tool{
		untrustedProjectTool{projectTool: &projectTool{
			id:                projectchat.IDListRuns,
			description:       listRunsDescription,
			parameters:        listRunsParameters,
			promptDescription: "list runs",
			promptOrder:       4,
			required:          requireNothing,
			call: func(ctx context.Context, args projectArguments) (string, error) {
				return host.ListRuns(ctx, sessionID, args.Pipeline, args.State)
			},
		}},
		untrustedProjectTool{projectTool: &projectTool{
			id:                projectchat.IDReadRun,
			description:       readRunDescription,
			parameters:        readRunParameters,
			promptDescription: "see how a run stands and what a block wrote",
			promptOrder:       5,
			required:          requireRun,
			call: func(ctx context.Context, args projectArguments) (string, error) {
				return host.ReadRun(ctx, sessionID, args.RunID, args.Block, args.Item)
			},
		}},
		&projectTool{
			id:                projectchat.IDStartRun,
			description:       startRunDescription,
			parameters:        startRunParameters,
			promptDescription: "start a run",
			promptOrder:       6,
			required:          requirePipeline,
			call: func(ctx context.Context, args projectArguments) (string, error) {
				return host.StartRun(ctx, sessionID, args.Pipeline, args.Inputs)
			},
		},
		&projectTool{
			id:                projectchat.IDStopRun,
			description:       stopRunDescription,
			parameters:        stopRunParameters,
			promptDescription: "stop a run",
			promptOrder:       7,
			required:          requireRun,
			call: func(ctx context.Context, args projectArguments) (string, error) {
				return host.StopRun(ctx, sessionID, args.RunID)
			},
		},
		&projectTool{
			id:                projectchat.IDSendToBlock,
			description:       sendToBlockDescription,
			parameters:        sendToBlockParameters,
			promptDescription: "write to a working AI block",
			promptOrder:       8,
			required:          requireMessage,
			call: func(ctx context.Context, args projectArguments) (string, error) {
				return host.SendToBlock(ctx, sessionID, args.SessionID, args.Message)
			},
		},
	}
}

func (t *projectTool) ID() string                  { return t.id }
func (t *projectTool) Description() string         { return t.description }
func (t *projectTool) Parameters() json.RawMessage { return json.RawMessage(t.parameters) }
func (t *projectTool) ParallelSafe() bool          { return false }

func (t *projectTool) PromptDeclaration() tool.PromptDeclaration {
	return tool.PromptDeclaration{
		Group: tool.PromptGroupPipelines, Order: t.promptOrder, Description: t.promptDescription,
	}
}

func (t *projectTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	var args projectArguments
	if err := json.Unmarshal(params, &args); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	if err := t.required(args); err != nil {
		return nil, err
	}

	text, err := t.call(ctx, args)
	if err != nil {
		return nil, fmt.Errorf("%w", err) // The executor already names the tool.
	}

	return &tool.Result{Output: text}, nil
}

func (untrustedProjectTool) UntrustedSource() {}

func (untrustedProjectTool) DirectOnly() {}

func (pipelineDocumentTool) DirectOnly() {}

func (t pipelineDocumentTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	result, err := t.projectTool.Execute(ctx, params)
	if err == nil {
		result.OversizeNotice = "This model's context cannot fit the whole pipeline. Ask the user to change it in the pipeline's editor."
	}

	return result, err
}

func (t untrustedProjectTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	result, err := t.projectTool.Execute(ctx, params)
	if err == nil {
		result.Untrusted = true
	}

	return result, err
}

func requireNothing(projectArguments) error { return nil }

func requirePipeline(args projectArguments) error {
	if strings.TrimSpace(args.Pipeline) == "" {
		return errors.New("pipeline is required")
	}

	return nil
}

func requireDocument(args projectArguments) error {
	if len(args.Document) == 0 {
		return errors.New("document is required")
	}

	return nil
}

func requireRun(args projectArguments) error {
	if args.RunID <= 0 {
		return errors.New("run_id is required")
	}

	return nil
}

func requireMessage(args projectArguments) error {
	if args.SessionID <= 0 {
		return errors.New("session_id is required")
	}

	if strings.TrimSpace(args.Message) == "" {
		return errors.New("message is required")
	}

	return nil
}
