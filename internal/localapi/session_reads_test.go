package localapi

import (
	"database/sql"
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/api/coagent/v1/coagentv1connect"
	"github.com/pilat/coagent/internal/controllerapi"
)

func TestSessionService_ListsAndReadsEveryRoot(t *testing.T) {
	t.Parallel()
	f := newAPIFixture(t)
	_ = inProcessRoot(t, f, "beta")
	id := inProcessRoot(t, f, "alpha")
	killed := inProcessRoot(t, f, "alpha")
	require.NoError(t, f.store.UpdateSessionModel(t.Context(), id, "live-model", "high"))
	require.NoError(t, f.store.UpdateSessionModel(t.Context(), killed, "old-model", "low"))
	require.NoError(t, f.store.SetSessionTitle(t.Context(), killed, "ended title"))
	require.NoError(t, f.store.WithTx(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(),
			`INSERT INTO schedules(session_id,cron_expr,input_message) VALUES (?, '0 9 * * *', '')`, id)
		return err
	}))
	_, err := f.store.MarkSessionKilledWithOutput(t.Context(), killed, 0)
	require.NoError(t, err)
	require.NoError(t, f.store.SetSessionTitle(t.Context(), id, "live title"))
	client := coagentv1connect.NewSessionServiceClient(inProcessClient(t, f, "alpha"))
	response, err := client.ListSessions(t.Context(), &coagentv1.ListSessionsRequest{})
	require.NoError(t, err)
	direct, err := f.factory.ForManager("alpha").(controllerapi.ChatFocusController).ChatSessions(t.Context(), "")
	require.NoError(t, err)
	require.Len(t, response.GetSessions(), 2)
	require.Len(t, direct, 2)
	assert.Equal(t, direct[0].ID, response.GetSessions()[0].GetId())
	assert.Equal(t, direct[0].Name, response.GetSessions()[0].GetName())
	assert.Equal(t, direct[0].Scheduled, response.GetSessions()[0].GetScheduled())
	assert.True(t, response.GetSessions()[0].GetScheduled())
	details, err := client.ListSessionDetails(t.Context(), &coagentv1.ListSessionDetailsRequest{})
	require.NoError(t, err)
	owned, err := f.factory.ForManager("alpha").ListSessions(t.Context())
	require.NoError(t, err)
	require.Len(t, details.GetSessions(), 3)
	require.Len(t, owned, 3)
	byID := make(map[int64]*coagentv1.SessionDetails)
	for _, session := range details.GetSessions() {
		byID[session.GetId()] = session
	}
	for _, session := range owned {
		got := byID[session.ID]
		require.NotNil(t, got)
		assert.Equal(t, session.WorkDir, got.GetWorkDir())
		assert.Equal(t, session.Model, got.GetModel())
		assert.Equal(t, session.ReasoningLevel, got.GetEffort())
		assert.Equal(t, session.Status, got.GetStatus())
		assert.Equal(t, session.KilledAt != nil, got.GetKilled())
		assert.Equal(t, session.ProjectName, got.GetProjectName())
		require.NotNil(t, got.GetCreatedAt())
		assert.False(t, got.GetCreatedAt().AsTime().IsZero())
	}
	assert.Equal(t, "ended title", byID[killed].GetTitle())
	require.NotNil(t, byID[killed].GetKilledAt())
	assert.Equal(t, "live title", byID[id].GetTitle())
	assert.Nil(t, byID[id].GetKilledAt())
	state, err := client.GetSessionKilled(t.Context(), &coagentv1.GetSessionKilledRequest{SessionId: id})
	require.NoError(t, err)
	assert.False(t, state.GetKilled())
	_, err = f.store.MarkSessionKilledWithOutput(t.Context(), id, 0)
	require.NoError(t, err)
	state, err = client.GetSessionKilled(t.Context(), &coagentv1.GetSessionKilledRequest{SessionId: id})
	require.NoError(t, err)
	assert.True(t, state.GetKilled())
}

func TestSessionService_RetiredModeChecksLiveRootAndAppScope(t *testing.T) {
	t.Parallel()

	f := newAPIFixture(t)
	own, other := f.webTree(t), f.webTree(t)
	operator := inProcessClient(t, f, "alpha")
	app := f.appClient(t, "beta", own.dir)
	get := connect.Spec{
		Procedure: coagentv1connect.SessionServiceGetOrchestratorModeProcedure, StreamType: connect.StreamTypeUnary,
	}
	set := connect.Spec{
		Procedure: coagentv1connect.SessionServiceSetOrchestratorModeProcedure, StreamType: connect.StreamTypeUnary,
	}
	for _, client := range []*connect.Client{operator, app} {
		var mode coagentv1.GetOrchestratorModeResponse

		err := client.CallUnary(t.Context(), get, &coagentv1.GetOrchestratorModeRequest{SessionId: own.root}, &mode)
		require.NoError(t, err)
		assert.False(t, mode.GetOn())
		err = client.CallUnary(t.Context(), set, &coagentv1.SetOrchestratorModeRequest{SessionId: own.root, On: true},
			&coagentv1.SetOrchestratorModeResponse{})
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
		assert.Equal(t, "orchestrator mode no longer exists; a project's chat steers its runs", refusalMessage(t, err))
	}
	err := app.CallUnary(t.Context(), get, &coagentv1.GetOrchestratorModeRequest{SessionId: other.root},
		&coagentv1.GetOrchestratorModeResponse{})
	assert.Equal(t, fmt.Sprintf("session %d not found", other.root), refusalMessage(t, err))
	err = operator.CallUnary(t.Context(), get, &coagentv1.GetOrchestratorModeRequest{SessionId: own.child},
		&coagentv1.GetOrchestratorModeResponse{})
	assert.Equal(t, fmt.Sprintf("#%d is not a live session", own.child), refusalMessage(t, err))
	_, err = f.store.MarkSessionKilledWithOutput(t.Context(), own.root, 0)
	require.NoError(t, err)
	err = operator.CallUnary(t.Context(), get, &coagentv1.GetOrchestratorModeRequest{SessionId: own.root},
		&coagentv1.GetOrchestratorModeResponse{})
	assert.Equal(t, fmt.Sprintf("#%d is not a live session", own.root), refusalMessage(t, err))
}
