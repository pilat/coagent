package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/bashsandbox"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

const (
	// defaultProcessDeadline is the model-facing absolute process deadline.
	defaultProcessDeadline = 10 * time.Minute

	// maxProcessDeadline is the thirty-minute hard cap.
	maxProcessDeadline = 30 * time.Minute

	maxOutputSize = 100 * 1024 // 100KB inline cap
	noOutput      = "(no output)"

	metaKeyProcessID = "process_id"
)

var (
	_ tool.Tool           = (*bashTool)(nil)
	_ tool.HookNamed      = (*bashTool)(nil)
	_ tool.TrailDeclarer  = (*bashTool)(nil)
	_ tool.PromptDeclarer = (*bashTool)(nil)
)

// bashParams are the parameters for the bash tool.
type bashParams struct {
	Command    string `json:"command"`
	Timeout    int    `json:"timeout,omitempty"`    // milliseconds
	WorkDir    string `json:"work_dir,omitempty"`   //
	Background bool   `json:"background,omitempty"` //
}

type bashTool struct {
	workDir   string
	runner    bashsandbox.Runner
	process   *processsupervisor.Processes
	access    *safefile.Access
	waitGuard *WaitGuard
}

func newBashToolWithAccess(
	workDir string,
	runner bashsandbox.Runner,
	process *processsupervisor.Processes,
	access *safefile.Access,
	waitGuard *WaitGuard,
) *bashTool {
	return &bashTool{
		workDir:   workDir,
		runner:    runner,
		process:   process,
		access:    access,
		waitGuard: waitGuard,
	}
}

func (t *bashTool) ID() string          { return "bash" }
func (t *bashTool) ParallelSafe() bool  { return false }
func (t *bashTool) Description() string { return bashDescription + backgroundDescriptionSuffix }

func (t *bashTool) HookName() tool.HookName {
	return tool.HookName{
		Name:    "Bash",
		Aliases: []string{"shell"},
	}
}

func (t *bashTool) TrailArgument() tool.TrailArgument {
	return tool.TrailArgument{Param: "command"}
}

func (t *bashTool) PromptDeclaration() tool.PromptDeclaration {
	return tool.PromptDeclaration{Group: tool.PromptGroupShell, Order: 1, Shell: true}
}

func (t *bashTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"command": {
				"type": "string",
				"description": "The command to execute"
			},
			"timeout": {
				"type": "integer",
				"description": "Absolute process deadline in milliseconds (default 600000, max 1800000; below 10000 expires in the foreground)"
			},
			"work_dir": {
				"type": "string",
				"description": "Working directory for the command (defaults to tool's working directory)"
			},
			"background": {
				"type": "boolean",
				"description": "Run immediately as a background process and return its ID and output path"
			}
		},
		"required": ["command"]
	}`)
}

//nolint:wsl_v5 // Validation and the pre-admission policy are intentionally adjacent.
func (t *bashTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	log := logger.Ctx(ctx).Named("tool.bash")

	var p bashParams
	if err := json.Unmarshal(params, &p); err != nil {
		log.Warn("invalid_parameters", zap.Error(err))

		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	if p.Command == "" {
		log.Warn("empty_command")

		return nil, errors.New("command is required")
	}
	if p.WorkDir == "" && !p.Background {
		if targets, reject := directProjectCatTargets(p.Command, t.access); reject {
			return &tool.Result{
				Title:   "use read for project files",
				Output:  catPolicyResult(targets),
				IsError: true,
			}, nil
		}
	}

	if err := t.refuseLongWait(ctx, p); err != nil {
		return nil, err
	}

	deadline := processDeadline(p.Timeout)
	workDir := t.workDir

	if p.WorkDir != "" {
		workDir = p.WorkDir
	}

	log.Debug("executing",
		zap.String("workDir", workDir),
		zap.Duration("deadline", deadline),
		zap.Bool("background", p.Background),
	)

	return t.run(ctx, p, workDir, deadline)
}

// processDeadline resolves the model-provided timeout: omitted/nonpositive
// selects the default; clamping happens on the millisecond value so an
// overflow cannot wrap negative and bypass the cap.
func processDeadline(ms int) time.Duration {
	if ms <= 0 {
		return defaultProcessDeadline
	}

	const capMs = int64(maxProcessDeadline / time.Millisecond)
	if int64(ms) >= capMs {
		return maxProcessDeadline
	}

	return time.Duration(ms) * time.Millisecond
}

func (t *bashTool) run(
	ctx context.Context,
	p bashParams,
	workDir string,
	deadline time.Duration,
) (*tool.Result, error) {
	start := time.Now()
	foregroundOnly := deadline < tool.InTurnWaitLimit

	if t.process == nil {
		return t.runDirect(ctx, p, workDir, deadline)
	}

	// Unadvertised candidates produce no completion unless the grace expires.
	spec := processsupervisor.Spec{
		Command:    p.Command,
		ToolCallID: tool.CallIDFromContext(ctx),
		Deadline:   deadline,
		Advertise:  p.Background && !foregroundOnly,
	}

	process, err := t.process.Start(ctx, spec, func(processCtx context.Context) (*exec.Cmd, error) {
		// The sandbox runner keeps command-construction authority.
		cmd, cmdErr := t.runner.ShellCommand(processCtx, p.Command, workDir)
		if cmdErr != nil {
			return nil, fmt.Errorf("create bash command: %w", cmdErr)
		}

		return cmd, nil
	})
	if err != nil {
		if errors.Is(err, processsupervisor.ErrSlotLimit) {
			return nil, t.slotLimitError(ctx, err)
		}

		return nil, fmt.Errorf("start process: %w", err)
	}

	if foregroundOnly {
		return t.waitForegroundTerminal(ctx, process, p.Command)
	}

	if p.Background {
		return t.startedResult(ctx, process.Record(), false), nil
	}

	return t.finishForegroundGrace(ctx, process, p.Command, start.Add(tool.InTurnWaitLimit))
}

//nolint:wsl_v5 // Promotion outcomes form one lifecycle decision.
func (t *bashTool) finishForegroundGrace(
	ctx context.Context,
	process *processsupervisor.Process,
	command string,
	until time.Time,
) (*tool.Result, error) {
	if result, ok, err := t.waitForeground(ctx, process, until, command); ok || err != nil {
		return result, err
	}

	lifecycleCtx := context.WithoutCancel(ctx)

	advertised, err := t.process.Advertise(lifecycleCtx, process)
	if errors.Is(err, processsupervisor.ErrSlotLimit) {
		return t.waitForegroundTerminal(ctx, process, command)
	}
	if err != nil {
		return nil, t.abortCandidate(lifecycleCtx, process, sessionwire.ProcessIntentDaemonShutdown,
			fmt.Errorf("promote background process: %w", err))
	}

	if !advertised {
		return t.waitForegroundTerminal(ctx, process, command)
	}

	return t.startedResult(lifecycleCtx, process.Record(), true), nil
}

func (t *bashTool) abortCandidate(
	ctx context.Context,
	process *processsupervisor.Process,
	intent sessionwire.ProcessIntent,
	cause error,
) error {
	_, cancelErr := t.process.Cancel(ctx, process.Record().ID, intent)
	removeErr := t.process.RemoveOutput(process)

	return errors.Join(cause, cancelErr, removeErr)
}
