package agentserver

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

func TestAsk_OnlyAMarkedDeadlineMeansAgentLoss(t *testing.T) {
	for _, test := range []struct {
		name     string
		attached bool
		cause    error
		want     error
	}{
		{
			name:  "not attached",
			cause: errAnswerOverdue,
			want:  context.DeadlineExceeded,
		},
		{
			name:     "attached",
			attached: true,
			cause:    errAnswerOverdue,
			want:     ErrAgentEnded,
		},
		{
			name:     "caller keeps agent",
			attached: true,
			want:     context.DeadlineExceeded,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server, _, _, _ := inProcessControlFixture(t)
				commands := server.treeControl(1)
				if test.attached {
					require.NoError(t, commands.attach())
				}
				ctx := t.Context()
				if !test.attached {
					// A caller may give up before an agent has attached.
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, recoverTimeout)
					defer cancel()
				}
				_, err := commands.ask(ctx, &agentv1.AttachResponse{
					Message: &agentv1.AttachResponse_RecoverProcesses{RecoverProcesses: &agentv1.RecoverProcesses{}},
				}, recoverTimeout, test.cause)
				require.ErrorIs(t, err, test.want)
				if test.attached && test.cause != nil {
					require.ErrorIs(t, <-commands.overdue, errAnswerOverdue)
				} else {
					assertNoOverdue(t, commands.overdue)
				}
			})
		})
	}
}
