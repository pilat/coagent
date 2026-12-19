package builtin

import (
	"context"
	"sort"

	"github.com/pilat/coagent/internal/sessionwire"
)

func (l *testLedgers) AddMCPServer(
	ctx context.Context,
	sessionID int64,
	global bool,
	server sessionwire.MCPServer,
) error {
	project, err := l.registryScope(ctx, sessionID, global)
	if err != nil {
		return err
	}

	return l.registry.Add(ctx, project, server)
}

func (l *testLedgers) RemoveMCPServer(ctx context.Context, sessionID int64, global bool, name string) error {
	project, err := l.registryScope(ctx, sessionID, global)
	if err != nil {
		return err
	}

	return l.registry.Remove(ctx, project, name)
}

func (l *testLedgers) SetMCPServerEnabled(
	ctx context.Context,
	sessionID int64,
	global bool,
	name string,
	enabled bool,
) error {
	project, err := l.registryScope(ctx, sessionID, global)
	if err != nil {
		return err
	}

	return l.registry.SetEnabled(ctx, project, name, enabled)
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
