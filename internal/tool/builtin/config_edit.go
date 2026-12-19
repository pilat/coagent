package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

const restartNotice = "A valid change is written at once and restarts the daemon when your reply ends; " +
	"if the daemon cannot start on the new configuration, the change is rolled back and the user is told."

const appliedRestartNote = "The daemon restarts as soon as this reply ends; reply briefly and make no further tool calls. " +
	"If it cannot start on the new configuration, it rolls back and the user is told."

const configDisplayPath = "~/" + coagenthome.DirName + "/" + coagenthome.ConfigFileName

// wholeDocumentRule is repeated in the description, the parameter and every
// refusal because a model that sends only its change wipes the rest.
const wholeDocumentRule = "config_edit is not a patch or merge: the document replaces the ENTIRE configuration " +
	"in " + configDisplayPath + ", and every section or entry missing from it is DELETED " +
	"(providers, models, managers, marketplaces, sandbox, tools and everything else). " +
	"First read the current file with config_read, change only what the user asked for, and send back " +
	"the complete document with every untouched section copied verbatim. Never send a fragment or only the changed keys. " +
	"If you cannot read the current file, stop and ask the operator for it; never reconstruct it from memory."

const editAuthorityDoc = wholeDocumentRule + " " +
	"Use only when the user explicitly requests a configuration change. A /config prefix alone is not a change request. " +
	"Answer configuration questions without calling this tool. " +
	"Never ask for a credential in chat; a pasted secret lands in history and must be rotated. " +
	"Credentials may be literal values or ${VAR} references to entries in " + secretsDisplayPath + ", " +
	"which the operator maintains by hand outside this protocol. " +
	"An invalid candidate is refused immediately with nothing written. " +
	"The sandbox is one ordered list of allow/deny path rules under sandbox.rules and sandbox.projects.<path>.rules; " +
	"the last matching rule decides. The current project's daemon-owned process output is always read-only after " +
	"all operator rules. A rule that buries a project's own writability is refused. " +
	"browser.mcp_name names the MCP server whose tools the browser subagent alone uses; without the section there is no browser subagent. " +
	"Optional browser.model (an id from models) pins every new browser child; browser.effort requires it and must be " +
	"one of that model's effort levels. browser.tools lists built-in tool ids the browser may also use; " +
	"ids the browser cannot be granted are ignored."

const documentParamDoc = "The COMPLETE configuration YAML: the full current " + configDisplayPath +
	" with only the requested change applied. It replaces the entire configuration; any section or entry " +
	"omitted here is deleted. Never a fragment. Credentials may be literal values; ${VAR} references to " +
	secretsDisplayPath + " keep working but their entries are maintained by hand outside this protocol."

// RefusalReminder rides on every config_edit refusal, where a model fixing the
// error is most tempted to shrink the document further.
const RefusalReminder = "The live configuration is unchanged. Retry with the full current document from " +
	configDisplayPath + ": the replacement must still contain every section you were not asked to change."

var (
	_ tool.Tool               = (*configEditTool)(nil)
	_ tool.ActivationDeclarer = (*configEditTool)(nil)
)

// Configuration keeps document values on the server while the tool owns its wording.
type Configuration interface {
	ReadConfig(ctx context.Context, sessionID int64) (string, error)
	EditConfig(ctx context.Context, sessionID int64, document string) (sessionwire.ConfigEdit, error)
}

type configEditTool struct {
	edit      func(ctx context.Context, sessionID int64, document string) (sessionwire.ConfigEdit, error)
	sessionID int64
}

type configEditParams struct {
	Document string `json:"document"`
}

// NewConfigEdit keeps the current session's grant check beside the model-facing tool.
func NewConfigEdit(sessionID int64, configuration Configuration) tool.Tool {
	t := &configEditTool{sessionID: sessionID}
	if configuration != nil {
		t.edit = configuration.EditConfig
	}

	return t
}

func (t *configEditTool) ID() string { return tool.IDConfigEdit }

func (t *configEditTool) ParallelSafe() bool { return false }

func (t *configEditTool) Description() string {
	return editAuthorityDoc + " " + restartNotice
}

func (t *configEditTool) ActivationCommands() []string { return []string{tool.ConfigCommand} }

func (t *configEditTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
  "type": "object",
  "properties": {
    "document": {"type": "string", "description": "` + documentParamDoc + `"}
  },
  "required": ["document"]
}`)
}

func (t *configEditTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	var p configEditParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("parse parameters: %w", err)
	}

	if !tool.ActivationGranted(ctx, t.sessionID, tool.IDConfigEdit, tool.ConfigCommand) {
		//nolint:staticcheck // Exact activation refusal is the model-facing authority contract.
		return nil, errors.New(noConfigActivationMessage)
	}

	if t.edit == nil {
		return nil, errors.New("this daemon cannot change its own configuration")
	}

	if p.Document == "" {
		return nil, errors.New(sessionwire.ConfigDocumentRequiredText())
	}

	result, err := t.edit(ctx, t.sessionID, p.Document)
	if err != nil {
		return nil, err
	}

	if result.Refusal != "" {
		return nil, errors.New(result.Refusal + "\n" + RefusalReminder)
	}

	return &tool.Result{
		Output:         "Config applied: " + result.Summary + ". " + appliedRestartNote,
		DirectMessages: []string{"Config applied — the daemon restarts to load it."},
	}, nil
}
