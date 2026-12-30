package managercontrol

import (
	"context"
	"encoding/json"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionevent"
)

type Backend interface {
	CreateSession(context.Context, int64, string, string, map[string]any) (int64, error)
	SendToSessionResolved(context.Context, int64, string, string, []string) (int64, error)
	SaveInputFile(context.Context, int64, string, []byte) (string, error)
	TurnOver(context.Context, int64) (int64, bool, error)
	SetModel(context.Context, int64, string, string) error
	HasActiveLoop(int64) bool
	NotifySession(int64, sessionevent.Notification)
	projectChanger
	treeReader
	transcriptRenderer
	appBackend
	modelProviders
}

// pipelineBackend changes pipelines; reads go to the PipelineReader.
type pipelineBackend interface {
	SavePipeline(
		context.Context, int64, controllerapi.Pipeline,
	) (controllerapi.Pipeline, []controllerapi.PipelineProblem, error)
	RemovePipeline(ctx context.Context, id int64) error
}

type appBackend interface {
	SpawnForApp(context.Context, string, string, string) (int64, error)
	SendForApp(context.Context, string, int64, string, string, []string) (int64, error)
	StopForApp(context.Context, string, int64) (int64, error)
	KillForApp(context.Context, string, int64) (int64, error)
}

type treeReader interface {
	Skills(ctx context.Context, sessionID int64) ([]controllerapi.ConfigSkillInfo, error)
	OutputFile(context.Context, int64, int64, int64, int) (controllerapi.OutputFileContent, error)
	SessionStatus(context.Context, int64) (controllerapi.SessionStatusInfo, error)
	BackgroundProcesses(context.Context, int64, string, int) ([]controllerapi.BackgroundProcessInfo, bool, error)
	BackgroundProcessOutput(context.Context, int64, string, int) (controllerapi.BackgroundProcessOutput, error)
	ToolCall(context.Context, int64, string, int) (controllerapi.ToolCallDetail, error)
}

// transcriptRenderer turns stored transcript rows into what a chat client displays.
type transcriptRenderer interface {
	TrailCalls(raw json.RawMessage, workDir string) []controllerapi.ToolCallInfo
	CompactionSummary(text string) (string, bool)
	ClientText(text string, width int) (string, bool)
	MaskClientText(text string) string
}

type projectChanger interface {
	pipelineBackend
	RemoveBox(ctx context.Context, projectID int64, image string, withHome bool) error
	ReplaceBox(ctx context.Context, projectID int64, image string) error
}

type modelProviders interface {
	CheckModels(ctx context.Context, candidate *config.Config) error
	ProviderModels(ctx context.Context, provider config.ProviderEntry) ([]string, error)
}
