package agentserver

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

func TestReads_ANewlyAttachedAgentGetsItsWholeDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		commands := server.treeControl(1)
		overdue := server.Overdue(token)
		server.Launched(token)
		result := deadlineCall(func() error {
			_, err := server.Branch(t.Context(), 1)
			return err
		})
		synctest.Wait()
		time.Sleep(readTimeout - time.Second)
		require.NoError(t, commands.attach())
		time.Sleep(time.Second)
		synctest.Wait()
		assertNoOverdue(t, overdue)
		select {
		case err := <-result:
			t.Fatalf("a just-attached agent lost its read deadline: %v", err)
		default:
		}
		time.Sleep(readTimeout - 2*time.Second)
		synctest.Wait()
		assertNoOverdue(t, overdue)
		request := commands.queue[len(commands.queue)-1]
		require.True(t, commands.answer(&agentv1.AnswerRequest{RequestId: request.GetRequestId()}))
		require.NoError(t, <-result)
	})
}

func TestReads_WaitForAttachmentBeforeStartingTheirDeadline(t *testing.T) {
	for _, test := range []struct {
		name     string
		launched bool
	}{
		{name: "queued before launch"},
		{name: "launched but unattached", launched: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server, _, token, _ := inProcessControlFixture(t)
				commands := server.treeControl(1)
				var overdue <-chan error
				if test.launched {
					overdue = server.Overdue(token)
					server.Launched(token)
				}
				var branch string
				result := deadlineCall(func() error {
					var err error
					branch, err = server.Branch(t.Context(), 1)
					return err
				})
				synctest.Wait()
				time.Sleep(2 * readTimeout)
				synctest.Wait()
				select {
				case err := <-result:
					t.Fatalf("read deadline started before its agent attached: %v", err)
				default:
				}
				if !test.launched {
					overdue = server.Overdue(token)
					server.Launched(token)
				}
				require.NoError(t, commands.attach())
				time.Sleep(readTimeout - time.Second)
				synctest.Wait()
				assertNoOverdue(t, overdue)
				select {
				case err := <-result:
					t.Fatalf("newly attached agent did not get its whole read deadline: %v", err)
				default:
				}
				request := commands.queue[len(commands.queue)-1]
				require.True(t, commands.answer(&agentv1.AnswerRequest{
					RequestId: request.GetRequestId(),
					Branch:    "ready",
				}))
				require.NoError(t, <-result)
				require.Equal(t, "ready", branch)
			})
		})
	}
}
