package agentserver

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestCancelProcesses_BeforeTheLaunchHasNothingToEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		commands := server.treeControl(1)
		done := deadlineCall(func() error {
			return server.CancelProcesses(t.Context(), 1, []int64{1}, sessionwire.ProcessIntentSessionStopped)
		})
		synctest.Wait()
		select {
		case err := <-done:
			require.NoError(t, err)
		default:
			t.Fatal("an agent still preparing held process cancellation")
		}
		assert.Empty(t, commands.requests)
		assert.Len(t, commands.queue, 1)
		time.Sleep(2 * stopTimeout)
		synctest.Wait()
		assertNoOverdue(t, server.Overdue(token))
	})
}

func TestRetireSession_BeforeTheLaunchHasNothingToEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		commands := server.treeControl(1)
		done := server.RetireSession(1, 1)
		select {
		case err := <-done:
			require.NoError(t, err)
		default:
			t.Fatal("an agent still preparing held session retirement")
		}
		assert.Empty(t, commands.requests)
		assert.Len(t, commands.queue, 1)
		time.Sleep(2 * stopTimeout)
		synctest.Wait()
		assertNoOverdue(t, server.Overdue(token))
	})
}

func TestAttachDeadline_StartsWithTheLaunch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		overdue := server.Overdue(token)
		time.Sleep(2 * attachTimeout)
		synctest.Wait()
		assertNoOverdue(t, overdue)
		server.Launched(token)
		time.Sleep(attachTimeout - time.Second)
		synctest.Wait()
		assertNoOverdue(t, overdue)
		time.Sleep(time.Second)
		synctest.Wait()
		select {
		case cause := <-overdue:
			require.ErrorIs(t, cause, errAttachOverdue)
		default:
			t.Fatal("the launched agent did not reach its attach deadline")
		}
	})
}

func TestShutdown_BeforeTheLaunchEndsThePreparation(t *testing.T) {
	server, _, token, _ := inProcessControlFixture(t)
	server.Shutdown(token)
	select {
	case cause := <-server.Overdue(token):
		require.ErrorIs(t, cause, errNotLaunched)
	default:
		t.Fatal("shutdown did not end preparation")
	}
	assert.Len(t, server.treeControl(1).queue, 1)
}
