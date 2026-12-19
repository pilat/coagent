package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
)

// secretsDisplayPath is the secrets file path as shown to the model.
const secretsDisplayPath = "~/" + coagenthome.DirName + "/" + coagenthome.SecretsFileName

// nextRunNotice is on every mutating result: a change lands in the tool set at the
// next run, never the current one.
const nextRunNotice = "Takes effect from the next run."

// configTurnNotice keeps the model asking the user instead of retrying a refused change.
const configTurnNotice = "Runs only when the current user message begins with " + tool.ConfigCommand +
	", and that message authorizes a single change; otherwise ask the user to send one instead of calling this tool."

const noConfigActivationMessage = "This change requires a current user message beginning with " +
	tool.ConfigCommand + "."

const scopeParamDoc = "Where the server lives: \"global\" (every project) or \"project\" (this project only). " +
	"A project server of the same name overrides the global one."

const envParamDoc = "Environment variables for the server. Secrets MUST be written as ${NAME} references " +
	"resolved from " + secretsDisplayPath + " at launch — never paste a literal token, it would be stored in plaintext."

// argsParamDoc closes the loophole envParamDoc alone leaves: many MCP servers also
// accept a credential as a flag, and args are stored and listed in full.
const argsParamDoc = "Command arguments. Never put a credential here — args are stored verbatim and shown by " +
	"mcp_list. A server that wants a key as a flag should read it from env instead."

var (
	_ tool.ActivationDeclarer = (*mcpAddTool)(nil)
	_ tool.ActivationDeclarer = (*mcpRemoveTool)(nil)
	_ tool.ActivationDeclarer = (*mcpEnableTool)(nil)
	_ tool.ActivationDeclarer = (*mcpDisableTool)(nil)
	_ tool.Tool               = (*mcpListTool)(nil)
)

type (
	// mcpDeps holds the registry and the session whose /config grant authorizes
	// each change, plus whether that session can address project scope.
	mcpDeps struct {
		store      MCPRegistry
		sessionID  int64
		hasProject bool
	}

	mcpAddTool     struct{ mcpDeps }
	mcpRemoveTool  struct{ mcpDeps }
	mcpEnableTool  struct{ mcpDeps }
	mcpDisableTool struct{ mcpDeps }
	mcpListTool    struct{ mcpDeps }

	mcpAddParams struct {
		Name    string            `json:"name"`
		Scope   string            `json:"scope"`
		Command string            `json:"command"`
		Args    []string          `json:"args"`
		Env     map[string]string `json:"env"`
	}

	mcpNameParams struct {
		Name  string `json:"name"`
		Scope string `json:"scope"`
	}

	mcpScope struct {
		global bool
		label  string
	}
)

// NewMCPRegistryTools binds registry changes and listings to the calling session.
func NewMCPRegistryTools(store MCPRegistry, sessionID int64, hasProject bool) []tool.Tool {
	deps := mcpDeps{
		store:      store,
		sessionID:  sessionID,
		hasProject: hasProject,
	}

	return []tool.Tool{
		&mcpAddTool{mcpDeps: deps},
		&mcpRemoveTool{mcpDeps: deps},
		&mcpEnableTool{mcpDeps: deps},
		&mcpDisableTool{mcpDeps: deps},
		&mcpListTool{mcpDeps: deps},
	}
}

func (t *mcpAddTool) ID() string { return tool.IDMCPAdd }

func (t *mcpAddTool) ParallelSafe() bool { return false }

func (t *mcpAddTool) Description() string {
	return "Register an MCP server. " + nextRunNotice + " " + configTurnNotice
}

func (t *mcpAddTool) ActivationCommands() []string { return []string{tool.ConfigCommand} }

func (t *mcpAddTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
  "type": "object",
  "properties": {
    "name": {"type": "string", "description": "Server name; MCP tools appear as mcp__<name>__<tool>."},
    "scope": {"type": "string", "enum": ["global", "project"], "description": ` +
		quote(scopeParamDoc) + `},
    "command": {"type": "string", "description": "Executable to launch, e.g. \"npx\"."},
    "args": {"type": "array", "items": {"type": "string"}, "description": ` +
		quote(argsParamDoc) + `},
    "env": {"type": "object", "additionalProperties": {"type": "string"}, "description": ` +
		quote(envParamDoc) + `}
  },
  "required": ["name", "scope", "command"]
}`)
}

func (t *mcpAddTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	var p mcpAddParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("parse parameters: %w", err)
	}

	if err := t.requireConfigTurn(ctx, t.ID()); err != nil {
		return nil, err
	}

	scope, err := t.scopeOf(p.Scope)
	if err != nil {
		return nil, err
	}

	if p.Name == "" || p.Command == "" {
		return nil, errors.New("name and command are required")
	}

	err = t.store.AddMCPServer(ctx, t.sessionID, scope.global, sessionwire.MCPServer{
		Name:    p.Name,
		Command: p.Command,
		Args:    p.Args,
		Env:     p.Env,
		Enabled: true,
	})
	if err != nil {
		return nil, fmt.Errorf("add mcp server: %w", err)
	}

	return receiptResult(fmt.Sprintf("Added MCP server %q in %s scope. %s", p.Name, scope.label, nextRunNotice)), nil
}

func (t *mcpRemoveTool) ID() string { return tool.IDMCPRemove }

func (t *mcpRemoveTool) ParallelSafe() bool { return false }

func (t *mcpRemoveTool) Description() string {
	return "Delete a registered MCP server. " + nextRunNotice + " " + configTurnNotice
}

func (t *mcpRemoveTool) ActivationCommands() []string { return []string{tool.ConfigCommand} }

func (t *mcpRemoveTool) Parameters() json.RawMessage { return nameScopeSchema() }

func (t *mcpRemoveTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	p, scope, err := t.parseGatedNameScope(ctx, t.ID(), params)
	if err != nil {
		return nil, err
	}

	if err := t.store.RemoveMCPServer(ctx, t.sessionID, scope.global, p.Name); err != nil {
		return nil, fmt.Errorf("remove mcp server: %w", err)
	}

	return receiptResult(
		fmt.Sprintf("Removed MCP server %q from %s scope. %s", p.Name, scope.label, nextRunNotice),
	), nil
}

func (t *mcpEnableTool) ID() string { return tool.IDMCPEnable }

func (t *mcpEnableTool) ParallelSafe() bool { return false }

func (t *mcpEnableTool) Description() string {
	return "Switch a registered MCP server back on. " + nextRunNotice + " " + configTurnNotice
}

func (t *mcpEnableTool) ActivationCommands() []string { return []string{tool.ConfigCommand} }

func (t *mcpEnableTool) Parameters() json.RawMessage { return nameScopeSchema() }

func (t *mcpEnableTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	p, scope, err := t.parseGatedNameScope(ctx, t.ID(), params)
	if err != nil {
		return nil, err
	}

	if err := t.store.SetMCPServerEnabled(ctx, t.sessionID, scope.global, p.Name, true); err != nil {
		return nil, fmt.Errorf("enable mcp server: %w", err)
	}

	return receiptResult(fmt.Sprintf("Enabled MCP server %q in %s scope. %s", p.Name, scope.label, nextRunNotice)), nil
}

func (t *mcpDisableTool) ID() string { return tool.IDMCPDisable }

func (t *mcpDisableTool) ParallelSafe() bool { return false }

func (t *mcpDisableTool) Description() string {
	return "Switch a registered MCP server off without deleting it. " + nextRunNotice + " " + configTurnNotice
}

func (t *mcpDisableTool) ActivationCommands() []string { return []string{tool.ConfigCommand} }

func (t *mcpDisableTool) Parameters() json.RawMessage { return nameScopeSchema() }

func (t *mcpDisableTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	p, scope, err := t.parseGatedNameScope(ctx, t.ID(), params)
	if err != nil {
		return nil, err
	}

	if err := t.store.SetMCPServerEnabled(ctx, t.sessionID, scope.global, p.Name, false); err != nil {
		return nil, fmt.Errorf("disable mcp server: %w", err)
	}

	return receiptResult(fmt.Sprintf("Disabled MCP server %q in %s scope. %s", p.Name, scope.label, nextRunNotice)), nil
}

func (t *mcpListTool) ID() string { return tool.IDMCPList }

func (t *mcpListTool) ParallelSafe() bool { return false }

func (t *mcpListTool) Description() string {
	return "List registered MCP servers, global and project, enabled and disabled."
}

func (t *mcpListTool) Parameters() json.RawMessage {
	return json.RawMessage(`{"type": "object", "properties": {}}`)
}

func (t *mcpListTool) Execute(ctx context.Context, _ json.RawMessage) (*tool.Result, error) {
	globals, project, err := t.store.ListMCPServers(ctx, t.sessionID)
	if err != nil {
		return nil, fmt.Errorf("list mcp servers: %w", err)
	}

	var b strings.Builder

	writeServerSection(&b, "Global", globals)
	b.WriteString("\n")
	writeServerSection(&b, "This project", project)

	return textResult(strings.TrimRight(b.String(), "\n")), nil
}
