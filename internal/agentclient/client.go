package agentclient

import (
	"context"
	"sync/atomic"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/tool/builtin"
)

var (
	_ session.Store            = (*Client)(nil)
	_ processsupervisor.Ledger = (*Client)(nil)
	_ builtin.Spawner          = (*Client)(nil)
	_ builtin.Ledgers          = (*Client)(nil)
	_ builtin.Configuration    = (*Client)(nil)
	_ builtin.WebSearcher      = (*Client)(nil)
	_ builtin.SentFileChecker  = (*Client)(nil)
	_ orchestrator.Host        = (*Client)(nil)
	_ builtin.ProjectHost      = (*Client)(nil)
)

// Client carries one tree's token through every protocol call.
type Client struct {
	lost          atomic.Bool
	control       agentv1connect.AgentServiceClient
	sessions      agentv1connect.SessionServiceClient
	models        agentv1connect.ModelServiceClient
	processes     agentv1connect.ProcessServiceClient
	subagents     agentv1connect.SubagentServiceClient
	orchestrator  agentv1connect.OrchestratorServiceClient
	project       agentv1connect.ProjectServiceClient
	schedules     agentv1connect.ScheduleServiceClient
	memories      agentv1connect.MemoryServiceClient
	mcpRegistry   agentv1connect.McpRegistryServiceClient
	budgets       agentv1connect.BudgetServiceClient
	configuration agentv1connect.ConfigServiceClient
	search        agentv1connect.WebSearchServiceClient
	sentFiles     agentv1connect.SentFileServiceClient
}

// New carries one tree token through every protocol capability.
func New(transport connect.Transport, token string) *Client {
	bearer := func(next connect.ClientFunc) connect.ClientFunc {
		return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
			info, _ := connect.CallInfoForClientContext(ctx)
			info.RequestHeader().Set("Authorization", "Bearer "+token)

			return next(ctx, spec)
		}
	}

	client := connect.NewClient(transport, bearer)

	return &Client{
		control:       agentv1connect.NewAgentServiceClient(client),
		sessions:      agentv1connect.NewSessionServiceClient(client),
		models:        agentv1connect.NewModelServiceClient(client),
		processes:     agentv1connect.NewProcessServiceClient(client),
		subagents:     agentv1connect.NewSubagentServiceClient(client),
		orchestrator:  agentv1connect.NewOrchestratorServiceClient(client),
		project:       agentv1connect.NewProjectServiceClient(client),
		schedules:     agentv1connect.NewScheduleServiceClient(client),
		memories:      agentv1connect.NewMemoryServiceClient(client),
		mcpRegistry:   agentv1connect.NewMcpRegistryServiceClient(client),
		budgets:       agentv1connect.NewBudgetServiceClient(client),
		configuration: agentv1connect.NewConfigServiceClient(client),
		search:        agentv1connect.NewWebSearchServiceClient(client),
		sentFiles:     agentv1connect.NewSentFileServiceClient(client),
	}
}
