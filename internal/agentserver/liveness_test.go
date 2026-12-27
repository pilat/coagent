package agentserver

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

type deadlineCase struct {
	name     string
	timeout  time.Duration
	cause    error
	waitErr  error
	attached bool
	start    func(t *testing.T, server *Server, token string) <-chan error
}

func TestDeadlines_MarkTheAgentOverdue(t *testing.T) {
	for _, test := range controlDeadlines() {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server, _, token, _ := inProcessControlFixture(t)
				overdue := server.Overdue(token)
				server.Launched(token)
				if test.attached {
					require.NoError(t, server.treeControl(1).attach())
					assert.True(t, server.Attached(token))
				}
				done := test.start(t, server, token)
				synctest.Wait()
				time.Sleep(test.timeout)
				synctest.Wait()
				if test.cause == nil {
					assertNoOverdue(t, overdue)
				} else {
					select {
					case cause := <-overdue:
						require.ErrorIs(t, cause, test.cause)
					default:
						t.Fatal("the agent was not marked overdue")
					}
				}
				server.End(token, ErrAgentEnded)
				if done != nil {
					require.ErrorIs(t, <-done, test.waitErr)
				}
			})
		})
	}
}

func TestDeadlines_AnAnswerStopsItsTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, _, token, _ := inProcessControlFixture(t)
		overdue := server.Overdue(token)
		server.Launched(token)
		commands := server.treeControl(1)
		require.NoError(t, commands.attach())
		answer := server.RetireSession(1, 1)
		request := commands.queue[len(commands.queue)-1]
		require.True(t, commands.answer(&agentv1.AnswerRequest{RequestId: request.GetRequestId()}))
		require.NoError(t, <-answer)
		time.Sleep(2 * stopTimeout)
		synctest.Wait()
		assertNoOverdue(t, overdue)
	})
}

func controlDeadlines() []deadlineCase {
	return []deadlineCase{
		{
			name:    "attach",
			timeout: attachTimeout,
			cause:   errAttachOverdue,
			start:   func(_ *testing.T, _ *Server, _ string) <-chan error { return nil },
		},
		{
			name:     "stop",
			timeout:  stopTimeout,
			cause:    ErrStopOverdue,
			waitErr:  ErrAgentEnded,
			attached: true,
			start: func(t *testing.T, server *Server, _ string) <-chan error {
				server.OpenRun(1, grantModelChoice("m"))
				run := server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				return deadlineCall(func() error {
					_, err := run.Wait(ctx)
					return err
				})
			},
		},
		{
			name:     "shutdown",
			timeout:  stopTimeout,
			cause:    ErrStopOverdue,
			attached: true,
			start: func(_ *testing.T, server *Server, token string) <-chan error {
				server.Shutdown(token)
				return nil
			},
		},
		{
			name:     "cancel processes",
			timeout:  stopTimeout,
			cause:    ErrStopOverdue,
			attached: true,
			start: func(t *testing.T, server *Server, _ string) <-chan error {
				return deadlineCall(func() error {
					return server.CancelProcesses(t.Context(), 1, []int64{1}, sessionwire.ProcessIntentSessionStopped)
				})
			},
		},
		{
			name:     "retire session",
			timeout:  stopTimeout,
			cause:    ErrStopOverdue,
			attached: true,
			start:    func(_ *testing.T, server *Server, _ string) <-chan error { return server.RetireSession(1, 1) },
		},
		{
			name:     "model",
			timeout:  modelTimeout,
			cause:    errAnswerOverdue,
			attached: true,
			start: func(_ *testing.T, server *Server, _ string) <-chan error {
				server.OpenRun(1, grantModelChoice("m"))
				server.Activate(1, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: 1}}, true, true)
				return server.SwitchModel(1, grantModelChoice("next"))
			},
		},
		{
			name:     "recover processes",
			timeout:  recoverTimeout,
			cause:    errAnswerOverdue,
			waitErr:  ErrAgentEnded,
			attached: true,
			start: func(t *testing.T, server *Server, _ string) <-chan error {
				return deadlineCall(func() error {
					_, err := server.RecoverProcesses(t.Context(), 1, nil)
					return err
				})
			},
		},
		{
			name:     "read",
			timeout:  readTimeout,
			cause:    errAnswerOverdue,
			waitErr:  ErrNoAnswer,
			attached: true,
			start: func(t *testing.T, server *Server, _ string) <-chan error {
				return deadlineCall(func() error {
					_, err := server.Branch(t.Context(), 1)
					return err
				})
			},
		},
		{
			name:     "upload",
			timeout:  uploadTimeout,
			cause:    errAnswerOverdue,
			waitErr:  ErrNoAnswer,
			attached: true,
			start: func(t *testing.T, server *Server, _ string) <-chan error {
				return deadlineCall(func() error {
					_, err := server.SaveInputFile(t.Context(), 1, 1, "input", []byte("x"))
					return err
				})
			},
		},
		{
			name:     "skills",
			timeout:  skillsTimeout,
			waitErr:  ErrNoAnswer,
			attached: true,
			start: func(t *testing.T, server *Server, _ string) <-chan error {
				return deadlineCall(func() error {
					_, err := server.ListSkills(t.Context(), 1)
					return err
				})
			},
		},
		{
			name:  "detach",
			cause: errDetached,
			start: func(t *testing.T, server *Server, token string) <-chan error {
				client := controlClient(server, token)
				stream := attachControl(t.Context(), t, client)
				require.NoError(t, stream.Close())
				return nil
			},
		},
	}
}

func deadlineCall(call func() error) <-chan error {
	done := make(chan error, 1)
	go func() { done <- call() }()
	return done
}

func assertNoOverdue(t *testing.T, overdue <-chan error) {
	t.Helper()
	select {
	case cause := <-overdue:
		t.Fatalf("the agent was incorrectly marked overdue: %v", cause)
	default:
	}
}
