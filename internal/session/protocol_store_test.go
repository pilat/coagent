package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type protocolSessionStore struct {
	*sessionstore.Store
	server     *agentserver.Server
	client     agentv1connect.SessionServiceClient
	budgets    agentv1connect.BudgetServiceClient
	lastResult *sessionwire.CommitResult
}

type sessionProtocolModel struct{}

type sessionProtocolBudgetOwner struct {
	agentserver.Budgets
	store *sessionstore.Store
}

func newProtocolSessionStore(t *testing.T, store *sessionstore.Store, sessionID int64) *protocolSessionStore {
	t.Helper()
	record, err := store.GetSession(t.Context(), sessionID)
	require.NoError(t, err)
	root := record.RootID
	if root == 0 {
		root = record.ID
	}

	server := agentserver.New(store, nil, nil, nil, nil, nil, nil, nil,
		sessionProtocolBudgetOwner{store: store}, nil, nil, nil)
	token, err := server.Open(root, sessionwire.Tree{})
	require.NoError(t, err)
	server.OpenRun(sessionID, agentserver.ModelChoice{Client: sessionProtocolModel{}})
	run := server.Activate(root, sessionwire.Opening{Record: record}, false, true)
	client := connect.NewClient(agentSocketTransport(t, server), func(next connect.ClientFunc) connect.ClientFunc {
		return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
			info, _ := connect.CallInfoForClientContext(ctx)
			info.RequestHeader().Set("Authorization", "Bearer "+token)

			return next(ctx, spec)
		}
	})
	agent := agentv1connect.NewAgentServiceClient(client)
	t.Cleanup(func() {
		_, err := agent.ReportRunEnd(
			context.WithoutCancel(t.Context()),
			&agentv1.ReportRunEndRequest{SessionId: sessionID},
		)
		require.NoError(t, err)
		_, err = run.Wait(context.WithoutCancel(t.Context()))
		require.NoError(t, err)
	})

	return &protocolSessionStore{
		Store:   store,
		server:  server,
		client:  agentv1connect.NewSessionServiceClient(client),
		budgets: agentv1connect.NewBudgetServiceClient(client),
	}
}

func (s *protocolSessionStore) Commit(
	ctx context.Context,
	commit sessionwire.Commit,
) (*sessionwire.CommitResult, error) {
	data, err := json.Marshal(commit)
	if err != nil {
		return nil, fmt.Errorf("encode test commit: %w", err)
	}

	response, err := s.client.Commit(ctx, &agentv1.CommitRequest{SessionId: commit.SessionID, Commit: data})
	if err != nil {
		return nil, restoreSessionProtocolError(err)
	}

	var result sessionwire.CommitResult
	if err := json.Unmarshal(response.GetResult(), &result); err != nil {
		return nil, fmt.Errorf("decode test commit result: %w", err)
	}

	s.lastResult = &result

	return &result, nil
}

func (s *protocolSessionStore) armBudget(
	ctx context.Context,
	sessionID int64,
	limits sessionwire.BudgetLimits,
) (sessionwire.BudgetChange, error) {
	wire := &agentv1.BudgetLimits{CostUsd: limits.CostUSD}
	if limits.Duration != nil {
		wire.Duration = durationpb.New(*limits.Duration)
	}

	response, err := s.budgets.ChangeBudget(ctx, &agentv1.ChangeBudgetRequest{
		SessionId: sessionID,
		Change:    &agentv1.ChangeBudgetRequest_Arm{Arm: wire},
	})
	if err != nil {
		return sessionwire.BudgetChange{}, restoreSessionProtocolError(err)
	}

	return sessionwire.BudgetChange{
		Budget: sessionwire.Budget{
			State:      response.GetBudget().GetState(),
			Generation: response.GetBudget().GetGeneration(),
		},
		Receipt: response.GetReceipt(),
	}, nil
}

func (sessionProtocolModel) Chat(
	context.Context,
	string,
	[]llmwire.Message,
	[]llmwire.ToolSchema,
	...llmwire.ChatOption,
) (*llmwire.Response, error) {
	return &llmwire.Response{}, nil
}

func (sessionProtocolModel) Close() error {
	return nil
}

func (o sessionProtocolBudgetOwner) ArmBudget(
	ctx context.Context,
	root *sessionwire.SessionRecord,
	inputID int64,
	limits sessionwire.BudgetLimits,
) (sessionwire.BudgetChange, error) {
	return (activationBudgetLedger{
		store:   o.store,
		inputID: inputID,
	}).ArmBudget(ctx, root.ID, limits)
}

func restoreSessionProtocolError(err error) error {
	code := connect.CodeOf(err)
	if code == connect.CodeAborted {
		return errors.Join(err, sessionwire.ErrInputResolved)
	}

	if code == connect.CodeCanceled {
		return errors.Join(err, context.Canceled)
	}

	if code == connect.CodeDeadlineExceeded {
		return errors.Join(err, context.DeadlineExceeded)
	}

	return err
}
