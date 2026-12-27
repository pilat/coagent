package agentserver

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

func TestAsk_UnlaunchedDeadlineStartsWithControlCreation(t *testing.T) {
	for _, timeout := range []time.Duration{readTimeout, uploadTimeout, skillsTimeout} {
		t.Run(timeout.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				commands := newControl()
				t.Cleanup(func() { commands.end(context.Canceled) })
				time.Sleep(attachTimeout - time.Second)
				result := preparationRead(t, commands, timeout)
				synctest.Wait()
				select {
				case err := <-result:
					t.Fatalf("the read gave up before its preparation deadline: %v", err)
				default:
				}
				time.Sleep(time.Second)
				synctest.Wait()
				select {
				case err := <-result:
					require.ErrorIs(t, err, context.DeadlineExceeded)
				default:
					t.Fatal("an unlaunched agent held the read beyond its preparation deadline")
				}
				assert.Empty(t, commands.requests)
				assert.False(t, commands.missed)
				assert.False(t, commands.ended)
				assertNoOverdue(t, commands.overdue)
			})
		})
	}
}

func TestAsk_AnExpiredPreparationDoesNotHoldANewRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		commands := newControl()
		t.Cleanup(func() { commands.end(context.Canceled) })
		time.Sleep(attachTimeout + time.Second)
		result := preparationRead(t, commands, skillsTimeout)
		synctest.Wait()
		select {
		case err := <-result:
			require.ErrorIs(t, err, context.DeadlineExceeded)
		default:
			t.Fatal("a later read restarted an expired preparation deadline")
		}
		assert.False(t, commands.missed)
		assertNoOverdue(t, commands.overdue)
	})
}

func TestReads_AttachmentDuringPreparationKeepsItsReadDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		result := deadlineCall(func() error {
			_, err := server.Branch(t.Context(), 1)
			return err
		})
		synctest.Wait()
		time.Sleep(readTimeout + readTimeout/2)
		server.Launched(token)
		require.NoError(t, server.treeControl(1).attach())
		time.Sleep(readTimeout - time.Second)
		synctest.Wait()
		select {
		case err := <-result:
			t.Fatalf("attachment shortened the read deadline: %v", err)
		default:
		}
		time.Sleep(time.Second)
		synctest.Wait()
		select {
		case err := <-result:
			require.ErrorIs(t, err, ErrNoAnswer)
		default:
			t.Fatal("the read waited beyond its attachment deadline")
		}
		select {
		case cause := <-server.Overdue(token):
			require.ErrorIs(t, cause, errAnswerOverdue)
		default:
			t.Fatal("an attached agent did not miss its read deadline")
		}
	})
}

func TestRecoverProcesses_PreparationAgeDoesNotShortenItsDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		time.Sleep(attachTimeout - time.Second)
		result := deadlineCall(func() error {
			_, err := server.RecoverProcesses(t.Context(), 1, nil)
			return err
		})
		synctest.Wait()
		time.Sleep(recoverTimeout - time.Second)
		synctest.Wait()
		select {
		case err := <-result:
			t.Fatalf("preparation shortened process recovery's deadline: %v", err)
		default:
		}
		time.Sleep(time.Second)
		synctest.Wait()
		select {
		case err := <-result:
			require.ErrorIs(t, err, context.DeadlineExceeded)
		default:
			t.Fatal("process recovery waited beyond its own request deadline")
		}
		assertNoOverdue(t, server.Overdue(token))
	})
}

func preparationRead(t *testing.T, commands *control, timeout time.Duration) <-chan error {
	t.Helper()
	return deadlineCall(func() error {
		_, err := commands.ask(t.Context(), &agentv1.AttachResponse{
			Message: &agentv1.AttachResponse_GetBranch{GetBranch: &agentv1.GetBranch{}},
		}, timeout, errAnswerOverdue)
		return err
	})
}
