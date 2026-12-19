package agentserver

import (
	"context"
	"maps"
	"slices"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// ListMcpServers exposes launch facts while keeping every environment-variable value on the server.
func (s *Server) ListMcpServers(
	ctx context.Context,
	request *agentv1.ListMcpServersRequest,
) (*agentv1.ListMcpServersResponse, error) {
	owner, err := s.rootCaller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	globals, project, err := s.mcpServers.ListAll(ctx, owner.ProjectID)
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.ListMcpServersResponse{
		Globals: mcpServerMessages(globals),
		Project: mcpServerMessages(project),
	}, nil
}

// ChangeMcpServer derives the project scope and initial enabled state from server authority.
func (s *Server) ChangeMcpServer(
	ctx context.Context,
	request *agentv1.ChangeMcpServerRequest,
) (*agentv1.ChangeMcpServerResponse, error) {
	owner, err := s.rootCaller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	var projectID *int64

	if !request.GetGlobal() {
		projectID = &owner.ProjectID
	}

	switch change := request.GetChange().(type) {
	case *agentv1.ChangeMcpServerRequest_Add:
		launch := change.Add
		if request.GetName() == "" || launch.GetCommand() == "" {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "mcp server name and command are required")
		}

		err = s.mcpServers.Add(ctx, projectID, sessionwire.MCPServer{
			Name:    request.GetName(),
			Command: launch.GetCommand(),
			Args:    launch.GetArgs(),
			Env:     launch.GetEnv(),
			Enabled: true,
		})
	case *agentv1.ChangeMcpServerRequest_Enabled:
		err = s.mcpServers.SetEnabled(ctx, projectID, request.GetName(), change.Enabled)
	case *agentv1.ChangeMcpServerRequest_Remove:
		err = s.mcpServers.Remove(ctx, projectID, request.GetName())
	default:
		return nil, connect.Errorf(connect.CodeInvalidArgument, "mcp server change is required")
	}

	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.ChangeMcpServerResponse{}, nil
}

func mcpServerMessages(servers []sessionwire.MCPServer) []*agentv1.McpServer {
	if len(servers) == 0 {
		return nil
	}

	messages := make([]*agentv1.McpServer, 0, len(servers))

	for _, server := range servers {
		messages = append(messages, &agentv1.McpServer{
			Name:     server.Name,
			Command:  server.Command,
			Args:     server.Args,
			EnvNames: slices.Sorted(maps.Keys(server.Env)),
			Enabled:  server.Enabled,
		})
	}

	return messages
}
