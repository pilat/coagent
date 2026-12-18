package agentclient

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/session"
)

var (
	_ session.Store            = (*Client)(nil)
	_ processsupervisor.Ledger = (*Client)(nil)
)

// Client carries one tree's token through every history, model and process call.
type Client struct {
	sessions  agentv1connect.SessionServiceClient
	models    agentv1connect.ModelServiceClient
	processes agentv1connect.ProcessServiceClient
}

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
		sessions:  agentv1connect.NewSessionServiceClient(client),
		models:    agentv1connect.NewModelServiceClient(client),
		processes: agentv1connect.NewProcessServiceClient(client),
	}
}
