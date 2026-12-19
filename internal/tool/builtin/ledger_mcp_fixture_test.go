package builtin

import (
	"context"
	"fmt"
	"sort"

	"github.com/pilat/coagent/internal/sessionwire"
)

func (l *testLedgers) AddMCPServer(
	ctx context.Context,
	sessionID int64,
	_ string,
	global bool,
	server sessionwire.MCPServer,
) (string, error) {
	project, err := l.registryScope(ctx, sessionID, global)
	if err != nil {
		return "", err
	}

	if err := l.registry.Add(ctx, project, server); err != nil {
		return "", err
	}

	l.receipt = fmt.Sprintf(
		"Added MCP server %q in %s scope. %s",
		server.Name,
		registryScopeName(global),
		sessionwire.MCPNextRunNotice,
	)

	return l.receipt, nil
}

func (l *testLedgers) RemoveMCPServer(
	ctx context.Context,
	sessionID int64,
	_ string,
	global bool,
	name string,
) (string, error) {
	project, err := l.registryScope(ctx, sessionID, global)
	if err != nil {
		return "", err
	}

	if err := l.registry.Remove(ctx, project, name); err != nil {
		return "", err
	}

	l.receipt = fmt.Sprintf(
		"Removed MCP server %q from %s scope. %s",
		name,
		registryScopeName(global),
		sessionwire.MCPNextRunNotice,
	)

	return l.receipt, nil
}

func (l *testLedgers) SetMCPServerEnabled(
	ctx context.Context,
	sessionID int64,
	_ string,
	global bool,
	name string,
	enabled bool,
) (string, error) {
	project, err := l.registryScope(ctx, sessionID, global)
	if err != nil {
		return "", err
	}

	if err := l.registry.SetEnabled(ctx, project, name, enabled); err != nil {
		return "", err
	}

	verb := "Disabled"
	if enabled {
		verb = "Enabled"
	}

	l.receipt = fmt.Sprintf(
		"%s MCP server %q in %s scope. %s",
		verb,
		name,
		registryScopeName(global),
		sessionwire.MCPNextRunNotice,
	)

	return l.receipt, nil
}

func registryScopeName(global bool) string {
	if global {
		return "global"
	}

	return "project"
}

func (l *testLedgers) ListMCPServers(ctx context.Context, sessionID int64) ([]MCPServerEntry, []MCPServerEntry, error) {
	record, err := l.sessions.GetSession(ctx, sessionID)
	if err != nil {
		return nil, nil, err
	}

	globals, project, err := l.registry.ListAll(ctx, record.ProjectID)

	return registryEntries(globals), registryEntries(project), err
}

func (l *testLedgers) registryScope(ctx context.Context, sessionID int64, global bool) (*int64, error) {
	record, err := l.sessions.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	project := &record.ProjectID
	if global {
		project = nil
	}

	return project, nil
}

func registryEntries(servers []sessionwire.MCPServer) []MCPServerEntry {
	var entries []MCPServerEntry

	for _, server := range servers {
		var names []string

		for name := range server.Env {
			names = append(names, name)
		}

		sort.Strings(names)
		entries = append(entries, MCPServerEntry{
			Name:     server.Name,
			Command:  server.Command,
			Args:     server.Args,
			EnvNames: names,
			Enabled:  server.Enabled,
		})
	}

	return entries
}
