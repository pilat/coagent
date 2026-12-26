package agentserver

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestReads_GiveUpAfterTheirDeadline(t *testing.T) {
	for _, test := range []struct {
		name    string
		timeout time.Duration
		read    func(ctx context.Context, server *Server) error
	}{
		{
			name:    "sent file",
			timeout: 10 * time.Second,
			read: func(ctx context.Context, server *Server) error {
				_, err := server.ReadSentFile(ctx, 1, sessionwire.File{Size: 1}, 0, 1)
				return err
			},
		},
		{
			name:    "process output",
			timeout: 10 * time.Second,
			read: func(ctx context.Context, server *Server) error {
				_, err := server.ReadProcessOutput(ctx, 1, "output", 1)
				return err
			},
		},
		{
			name:    "inspection",
			timeout: 10 * time.Second,
			read: func(ctx context.Context, server *Server) error {
				_, err := server.InspectFiles(ctx, 1, []string{"/input"})
				return err
			},
		},
		{
			name:    "branch",
			timeout: 10 * time.Second,
			read: func(ctx context.Context, server *Server) error {
				_, err := server.Branch(ctx, 1)
				return err
			},
		},
		{
			name:    "upload",
			timeout: 30 * time.Second,
			read: func(ctx context.Context, server *Server) error {
				_, err := server.SaveInputFile(ctx, 1, 1, "input", []byte("x"))
				return err
			},
		},
		{
			name:    "skills",
			timeout: 5 * time.Minute,
			read: func(ctx context.Context, server *Server) error {
				_, err := server.ListSkills(ctx, 1)
				return err
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server, client, _, _ := inProcessControlFixture(t)
				// Only an attached agent has a response deadline.
				require.NoError(t, server.treeControl(1).attach())
				started := time.Now()
				err := test.read(t.Context(), server)
				require.ErrorIs(t, err, ErrNoAnswer)
				assert.Equal(t, test.timeout, time.Since(started))
				commands := server.treeControl(1)
				assert.Empty(t, commands.requests)
				request := commands.queue[len(commands.queue)-1]
				_, err = client.Answer(t.Context(), &agentv1.AnswerRequest{RequestId: request.GetRequestId()})
				require.NoError(t, err, "the caller gave up, not the agent")
				assert.Empty(t, commands.abandoned)
				_, err = client.Answer(t.Context(), &agentv1.AnswerRequest{RequestId: request.GetRequestId()})
				assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
			})
		})
	}
}

func TestListSkills_AnExpiredWaitIsLoggedOnce(t *testing.T) {
	for _, kind := range []string{"wait expires", "caller cancels", "caller deadline", "agent ends"} {
		t.Run(kind, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server, _, token, _ := inProcessControlFixture(t)
				commands := server.treeControl(1)
				require.NoError(t, commands.attach())
				core, logs := observer.New(zap.DebugLevel)
				ctx, cancel := context.WithCancel(logger.ToContext(t.Context(), zap.New(core)))
				defer cancel()
				if kind == "caller deadline" {
					var stop context.CancelFunc
					ctx, stop = context.WithTimeout(ctx, time.Second)
					defer stop()
				}

				result := make(chan error, 1)
				go func() {
					_, err := server.ListSkills(ctx, 1)
					result <- err
				}()
				synctest.Wait()
				commands.mu.Lock()
				pending := len(commands.requests)
				commands.mu.Unlock()
				require.Equal(t, 1, pending)

				switch kind {
				case "caller cancels":
					cancel()
				case "agent ends":
					server.End(token, ErrAgentEnded)
				}

				require.ErrorIs(t, <-result, ErrNoAnswer)
				entries := logs.All()
				if kind != "wait expires" {
					assert.Empty(t, entries)

					return
				}

				require.Len(t, entries, 1)
				assert.Equal(t, "agentserver.control_requests", entries[0].LoggerName)
				assert.Equal(t, "answer_overdue", entries[0].Message)
				assert.Equal(t, zap.WarnLevel, entries[0].Level)
				assert.Equal(t, int64(1), entries[0].ContextMap()["root_id"])
			})
		})
	}
}

func TestReads_WithoutAnAgentAndWithOneThatEnds(t *testing.T) {
	t.Run("without an agent", func(t *testing.T) {
		server, _, token, ctx := controlFixture(t)
		server.End(token, ErrAgentEnded)
		_, err := server.ReadSentFile(ctx, 1, sessionwire.File{Size: 1}, 0, 1)
		require.ErrorIs(t, err, ErrNoAnswer)
	})
	t.Run("agent ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			server, _, token, ctx := inProcessControlFixture(t)
			result := make(chan error, 1)
			go func() {
				_, err := server.ReadSentFile(ctx, 1, sessionwire.File{Size: 1}, 0, 1)
				result <- err
			}()
			synctest.Wait()
			assert.Len(t, server.treeControl(1).requests, 1)
			server.End(token, ErrAgentEnded)
			require.ErrorIs(t, <-result, ErrNoAnswer)
		})
	})
	t.Run("caller cancels", func(t *testing.T) {
		server, _, _, ctx := controlFixture(t)
		ctx, cancel := context.WithCancel(ctx)
		cancel()
		_, err := server.ReadSentFile(ctx, 1, sessionwire.File{Size: 1}, 0, 1)
		require.ErrorIs(t, err, ErrNoAnswer)
		assert.Empty(t, server.treeControl(1).requests)
	})
}
