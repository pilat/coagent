package agentserver

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestEnd_ReleasesARunWhoseAgentIsGone(t *testing.T) {
	for _, attached := range []bool{false, true} {
		t.Run(fmt.Sprint(attached), func(t *testing.T) {
			server, _, token, ctx := controlFixture(t)
			cause := ErrAgentEnded
			if attached {
				require.NoError(t, server.treeControl(1).attach())
			} else {
				cause = errors.New("start the session's agent: program could not launch")
			}
			model := &protocolModel{}
			server.OpenRun(1, ModelChoice{
				Model:  "m",
				Client: model,
			})
			run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
			server.End(token, cause)
			_, err := run.Wait(ctx)
			require.ErrorIs(t, err, cause)
			assert.Equal(t, 1, model.closed)
			assert.NotContains(t, server.runs, int64(1))
			assert.Nil(t, server.currentGrant(1))
		})
	}
}

func TestEnd_AnswersWhatAnEndedAgentHasDone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		server.Launched(token)
		server.OpenRun(1, grantModelChoice("m"))
		server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
		first := server.RetireSession(1, 1)
		second := server.RetireSession(1, 2)
		model := server.SwitchModel(1, grantModelChoice("next"))
		cancelled := deadlineCall(func() error {
			return server.CancelProcesses(t.Context(), 1, []int64{1}, sessionwire.ProcessIntentSessionStopped)
		})
		read := deadlineCall(func() error {
			_, err := server.Branch(t.Context(), 1)
			return err
		})
		recovery := deadlineCall(func() error {
			_, err := server.RecoverProcesses(t.Context(), 1, nil)
			return err
		})
		synctest.Wait()
		server.End(token, ErrAgentEnded)
		require.NoError(t, <-first)
		require.NoError(t, <-second)
		require.NoError(t, <-model)
		require.NoError(t, <-cancelled)
		require.ErrorIs(t, <-read, ErrNoAnswer)
		require.ErrorIs(t, <-recovery, ErrAgentEnded)
		require.NoError(t, <-server.RetireSession(1, 1))
		require.NoError(t, server.CancelProcesses(t.Context(), 1, []int64{1}, sessionwire.ProcessIntentSessionStopped))
		assert.Nil(t, server.SwitchModel(1, grantModelChoice("gone")))
		assert.Empty(t, server.treeControl(1).requests)
		assert.Empty(t, server.treeControl(1).queue)
	})
}

func TestOpen_TheOlderTokenWorksUntilItsEnd(t *testing.T) {
	server, _, previous, ctx := controlFixture(t)
	previousControl := server.treeControl(1)
	next := openTestTree(t, server, 1)
	t.Cleanup(func() { server.End(next, ErrAgentEnded) })
	assert.NotSame(t, previousControl, server.treeControl(1))
	client := agentv1connect.NewSessionServiceClient(bearerClient(socketTransport(t, server), previous))
	_, err := client.ListPending(ctx, &agentv1.ListPendingRequest{SessionId: 1})
	require.NoError(t, err)
	server.End(previous, ErrAgentEnded)
	_, err = client.ListPending(ctx, &agentv1.ListPendingRequest{SessionId: 1})
	require.Error(t, err)
	nextClient := agentv1connect.NewSessionServiceClient(bearerClient(socketTransport(t, server), next))
	_, err = nextClient.ListPending(ctx, &agentv1.ListPendingRequest{SessionId: 1})
	require.NoError(t, err)
}

func TestActivate_WithoutAnAgentReleasesTheRun(t *testing.T) {
	server := New(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	model := &protocolModel{}
	server.OpenRun(1, ModelChoice{Model: "m", Client: model})
	run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := run.Wait(ctx)
	require.ErrorIs(t, err, ErrAgentEnded)
	assert.NotContains(t, server.runs, int64(1))
	assert.Equal(t, 1, model.closed)
}

func TestDiscardRun_RevokesAnUnactivatedRun(t *testing.T) {
	server, _, token, ctx := controlFixture(t)
	model := &protocolModel{}
	server.OpenRun(1, ModelChoice{
		Model:  "m",
		Client: model,
	})
	server.DiscardRun(1)
	assert.Equal(t, 1, model.closed)
	assert.NotContains(t, server.runs, int64(1))
	choice := &protocolModel{}
	assert.Nil(t, server.SwitchModel(1, ModelChoice{
		Model:  "next",
		Client: choice,
	}))
	assert.Equal(t, 1, choice.closed)
	client := agentv1connect.NewModelServiceClient(bearerClient(socketTransport(t, server), token))
	_, err := client.Chat(ctx, &agentv1.ChatRequest{
		SessionId: 1,
		Request:   []byte(`{"model":"m"}`),
	})
	require.Error(t, err)
	assert.Zero(t, model.calls)
}

func TestActivate_AfterAFailedStartNamesTheCause(t *testing.T) {
	for _, failure := range []error{
		errors.New("program could not launch"),
		context.Canceled,
		context.DeadlineExceeded,
		ErrAgentEnded,
	} {
		t.Run(failure.Error(), func(t *testing.T) {
			server, _, token, ctx := controlFixture(t)
			cause := NewStartError(fmt.Errorf("launch program: %w", failure))
			require.NotErrorIs(t, cause, context.Canceled)
			require.NotErrorIs(t, cause, context.DeadlineExceeded)
			require.NotErrorIs(t, cause, ErrAgentEnded)
			server.End(token, cause)
			server.OpenRun(1, grantModelChoice("m"))
			run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
			_, err := run.Wait(ctx)
			require.Equal(t, cause, err)
			_, err = server.Branch(ctx, 1)
			require.Equal(t, cause, err)
			_, err = server.RecoverProcesses(ctx, 1, nil)
			require.Equal(t, cause, err)
			assert.Empty(t, server.treeControl(1).requests)
			assert.Empty(t, server.treeControl(1).queue)
		})
	}
}
