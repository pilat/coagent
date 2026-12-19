package agentserver

import (
	"context"
	"time"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

func protocolMCPAndBudgetCases(record *sessionwire.SessionRecord) []protocolLedgerCase {
	caller := record.ID
	project := record.ProjectID
	server := sessionwire.MCPServer{
		Name:    "server",
		Command: "run",
		Args:    []string{"--stdio"},
		Env:     map[string]string{"TOKEN": "${TOKEN}"},
		Enabled: true,
	}
	cost := 5.0
	duration := 90500 * time.Millisecond
	limits := sessionwire.BudgetLimits{
		CostUSD:  &cost,
		Duration: &duration,
	}

	return []protocolLedgerCase{
		{
			name:     "add MCP server",
			rootOnly: true,
			command:  "/config",
			want: protocolLedgerCall{
				method:  "Add",
				project: &project,
				server:  server,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.AddMCPServer(ctx, caller, "mcp-call", false, server)

				return err
			},
		},
		{
			name:     "remove MCP server",
			rootOnly: true,
			command:  "/config",
			want: protocolLedgerCall{
				method: "Remove",
				name:   "server",
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.RemoveMCPServer(ctx, caller, "mcp-call", true, "server")

				return err
			},
		},
		{
			name:     "enable MCP server",
			rootOnly: true,
			command:  "/config",
			want: protocolLedgerCall{
				method:  "SetEnabled",
				project: &project,
				name:    "server",
				enabled: true,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.SetMCPServerEnabled(ctx, caller, "mcp-call", false, "server", true)

				return err
			},
		},
		{
			name:     "disable MCP server",
			rootOnly: true,
			command:  "/config",
			want: protocolLedgerCall{
				method: "SetEnabled",
				name:   "server",
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.SetMCPServerEnabled(ctx, caller, "mcp-call", true, "server", false)

				return err
			},
		},
		{
			name:     "list MCP servers",
			rootOnly: true,
			want: protocolLedgerCall{
				method:  "ListAll",
				project: &project,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, _, err := client.ListMCPServers(ctx, caller)

				return err
			},
		},
		{
			name:     "get budget",
			rootOnly: true,
			want: protocolLedgerCall{
				method: "GetBudget",
				caller: caller,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, _, err := client.GetBudget(ctx, caller)

				return err
			},
		},
		{
			name:     "arm budget",
			rootOnly: true,
			command:  "/budget",
			want: protocolLedgerCall{
				method: "ArmBudget",
				root:   record,
				callID: "budget-call",
				limits: limits,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.ArmBudget(ctx, caller, "budget-call", limits)

				return err
			},
		},
		{
			name:     "clear budget",
			rootOnly: true,
			command:  "/budget",
			want: protocolLedgerCall{
				method: "ClearBudget",
				caller: caller,
				callID: "budget-call",
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.ClearBudget(ctx, caller, "budget-call")

				return err
			},
		},
	}
}
