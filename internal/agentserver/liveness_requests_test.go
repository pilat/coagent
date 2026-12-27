package agentserver

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
)

func TestDeadlines_ARequestWaitsForItsAgentToAttach(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		commands := server.treeControl(1)
		server.Launched(token)
		answer := server.RetireSession(1, 1)
		time.Sleep(attachTimeout - time.Second)
		synctest.Wait()
		assertNoOverdue(t, commands.overdue)
		overdue := server.Overdue(token)
		require.NoError(t, commands.attach())
		time.Sleep(stopTimeout)
		synctest.Wait()
		select {
		case cause := <-overdue:
			require.ErrorIs(t, cause, ErrStopOverdue)
		default:
			t.Fatal("the attached agent did not miss its outstanding request's deadline")
		}
		server.End(token, ErrAgentEnded)
		require.NoError(t, <-answer)
	})
}

func TestDeadlines_ACallerCancelsWithoutKillingTheAgent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		overdue := server.Overdue(token)
		server.Launched(token)
		require.NoError(t, server.treeControl(1).attach())
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := server.Branch(ctx, 1)
		require.ErrorIs(t, err, ErrNoAnswer)
		time.Sleep(2 * readTimeout)
		synctest.Wait()
		assertNoOverdue(t, overdue)
		assert.Empty(t, server.treeControl(1).requests)
	})
}

func TestDeadlines_AReadBeforeLaunchDoesNotKillTheNextAgent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		// A canceled read must not become the next agent's deadline.
		ctx, cancel := context.WithTimeout(t.Context(), readTimeout)
		defer cancel()
		_, err := server.Branch(ctx, 1)
		require.ErrorIs(t, err, ErrNoAnswer)
		overdue := server.Overdue(token)
		server.Launched(token)
		require.NoError(t, server.treeControl(1).attach())
		time.Sleep(2 * readTimeout)
		synctest.Wait()
		assertNoOverdue(t, overdue)
	})
}

func TestDeadlines_ShutdownAllowsTheAgentToCloseItsStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, client, token, _ := inProcessControlFixture(t)
		overdue := server.Overdue(token)
		server.Launched(token)
		stream := attachControl(t.Context(), t, client)
		server.Shutdown(token)
		message, err := stream.Receive()
		require.NoError(t, err)
		require.NotNil(t, message.GetShutdown())
		require.NoError(t, stream.Close())
		synctest.Wait()
		assertNoOverdue(t, overdue)
		time.Sleep(stopTimeout - time.Second)
		synctest.Wait()
		assertNoOverdue(t, overdue)
		time.Sleep(time.Second)
		synctest.Wait()
		select {
		case cause := <-overdue:
			require.ErrorIs(t, cause, ErrStopOverdue)
		default:
			t.Fatal("an agent still closing after its shutdown deadline was not marked overdue")
		}
	})
}

func controlClient(server *Server, token string) agentv1connect.AgentServiceClient {
	return agentv1connect.NewAgentServiceClient(bearerClient(inProcessTransport(server), token))
}
