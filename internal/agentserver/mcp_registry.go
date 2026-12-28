package agentserver

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

// ListMcpServers masks registered secrets in launch facts; environment values stay on the server.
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

	var receipt string

	err = s.spendGrant(
		owner.ID,
		agentv1connect.McpRegistryServiceChangeMcpServerProcedure,
		func(inputID int64) (bool, error) {
			var changeErr error

			receipt, changeErr = s.changeMCP(ctx, owner, request)
			if changeErr != nil {
				return false, changeErr
			}

			return true, s.postReceipt(ctx, owner.ID, inputID, receipt)
		},
	)
	if err != nil {
		return nil, err
	}

	return &agentv1.ChangeMcpServerResponse{Receipt: receipt}, nil
}

func (s *Server) changeMCP(
	ctx context.Context,
	owner *sessionwire.SessionRecord,
	request *agentv1.ChangeMcpServerRequest,
) (string, error) {
	var projectID *int64
	scope := "global"

	if !request.GetGlobal() {
		projectID = &owner.ProjectID
		scope = "project"
	}

	var err error

	switch change := request.GetChange().(type) {
	case *agentv1.ChangeMcpServerRequest_Add:
		launch := change.Add
		if request.GetName() == "" || launch.GetCommand() == "" {
			return "", connect.Errorf(connect.CodeInvalidArgument, "mcp server name and command are required")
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
		return "", connect.Errorf(connect.CodeInvalidArgument, "mcp server change is required")
	}

	if err != nil {
		return "", callError(err)
	}

	return mcpChangeReceipt(request, scope), nil
}

func mcpChangeReceipt(request *agentv1.ChangeMcpServerRequest, scope string) string {
	verb := "Removed"
	preposition := "from"

	switch change := request.GetChange().(type) {
	case *agentv1.ChangeMcpServerRequest_Add:
		verb = "Added"
		preposition = "in"
	case *agentv1.ChangeMcpServerRequest_Enabled:
		verb = "Disabled"
		preposition = "in"

		if change.Enabled {
			verb = "Enabled"
		}
	}

	return fmt.Sprintf(
		"%s MCP server %q %s %s scope. %s",
		verb,
		request.GetName(),
		preposition,
		scope,
		sessionwire.MCPNextRunNotice,
	)
}

func mcpServerMessages(servers []sessionwire.MCPServer) []*agentv1.McpServer {
	if len(servers) == 0 {
		return nil
	}

	messages := make([]*agentv1.McpServer, 0, len(servers))

	for _, server := range servers {
		args := make([]string, len(server.Args))
		for i, arg := range server.Args {
			args[i] = logger.Redact(arg)
		}

		names := slices.Sorted(maps.Keys(server.Env))
		for i, name := range names {
			names[i] = logger.Redact(name)
		}

		messages = append(messages, &agentv1.McpServer{
			Name:     logger.Redact(server.Name),
			Command:  logger.Redact(server.Command),
			Args:     args,
			EnvNames: names,
			Enabled:  server.Enabled,
		})
	}

	return messages
}
