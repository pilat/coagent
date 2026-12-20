package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

func TestGatedChanges_RefuseLifecycleStatusesBeforeTheChange(t *testing.T) {
	for _, change := range []string{"mcp", "config"} {
		for _, status := range []sessionwire.SessionStatus{
			sessionwire.SessionStatusStopping,
			sessionwire.SessionStatusTerminating,
			sessionwire.SessionStatusKilled,
			"unknown",
		} {
			for _, unfired := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/unfired=%t", change, status, unfired), func(t *testing.T) {
					h := newConfigHarness(t)
					root := h.sessionID
					inputID := grantAgentTurn(t, h.harness, root, tool.ConfigCommand)
					connection := statusConnection(h.harness, root)
					before := h.session(root)
					messageCount := len(h.messages(root))
					commit := sessionwire.Commit{
						SessionID: root,
						Messages: []*transcript.Message{{
							Role:    "assistant",
							Content: "must not land",
						}},
					}
					if unfired {
						commit.Unfired.State.Status = &status
					} else {
						commit.State.Status = &status
					}

					err := sendStatusCommit(t, h.harness, connection, commit)
					assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
					assert.Equal(t, before.Status, h.session(root).Status)
					assert.Len(t, h.messages(root), messageCount)
					assert.Zero(t, h.countOutbox(root, func(content string) bool { return content == "must not land" }))
					want := changeAfterStatusCommit(t, h, connection, change)
					var receipts []outboxRow

					for _, row := range h.outbox(root) {
						if row.SourceKey == sessionwire.ActivationAppliedKey(inputID) {
							receipts = append(receipts, row)
						}
					}

					require.Len(t, receipts, 1)
					assert.Equal(t, want, receipts[0].Content)
				})
			}
		}
	}
}

func TestCommit_AcceptsEveryStatusTheLoopSets(t *testing.T) {
	for _, status := range []sessionwire.SessionStatus{
		sessionwire.SessionStatusActive,
		sessionwire.SessionStatusCompleted,
		sessionwire.SessionStatusSuspended,
		sessionwire.SessionStatusError,
		sessionwire.SessionStatusStopped,
	} {
		for _, unfired := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/unfired=%t", status, unfired), func(t *testing.T) {
				h := newHarness(t, harnessOptions{})
				root := h.createRoot(nil)
				connection := statusConnection(h, root)
				commit := sessionwire.Commit{SessionID: root}
				if unfired {
					commit.Unfired.State.Status = &status
				} else {
					commit.State.Status = &status
				}

				require.NoError(t, sendStatusCommit(t, h, connection, commit))
				assert.Equal(t, status, h.session(root).Status)
				require.NoError(t, sendStatusCommit(t, h, connection, sessionwire.Commit{SessionID: root}))
			})
		}
	}
}

func statusConnection(h *harness, root int64) *connect.Client {
	server := h.mgr.agents.server
	token, err := server.Open(root, sessionwire.Tree{})
	require.NoError(h.t, err)

	return connect.NewClient(server.Transport(), func(next connect.ClientFunc) connect.ClientFunc {
		return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
			info, _ := connect.CallInfoForClientContext(ctx)
			info.RequestHeader().Set("Authorization", "Bearer "+token)

			return next(ctx, spec)
		}
	})
}

func sendStatusCommit(t *testing.T, h *harness, connection *connect.Client, commit sessionwire.Commit) error {
	t.Helper()
	data, err := json.Marshal(commit)
	require.NoError(t, err)
	_, err = agentv1connect.NewSessionServiceClient(connection).Commit(h.ctx, &agentv1.CommitRequest{
		SessionId: commit.SessionID,
		Commit:    data,
	})

	return err
}

func changeAfterStatusCommit(t *testing.T, h *configHarness, connection *connect.Client, change string) string {
	t.Helper()
	if change == "mcp" {
		result, err := agentv1connect.NewMcpRegistryServiceClient(connection).
			ChangeMcpServer(h.ctx, &agentv1.ChangeMcpServerRequest{
				SessionId: h.sessionID,
				Name:      "added-server",
				Change:    &agentv1.ChangeMcpServerRequest_Add{Add: &agentv1.McpServerLaunch{Command: "run"}},
			})
		require.NoError(t, err)
		_, servers, err := h.mgr.mcpStore.ListAll(h.ctx, h.session(h.sessionID).ProjectID)
		require.NoError(t, err)
		require.Len(t, servers, 1)
		assert.Equal(t, "added-server", servers[0].Name)
		want := `Added MCP server "added-server" in project scope. Takes effect from the next run.`
		if result != nil {
			assert.Equal(t, want, result.GetReceipt())
		}

		return want
	}

	result, err := agentv1connect.NewConfigServiceClient(connection).EditConfig(h.ctx, &agentv1.EditConfigRequest{
		SessionId: h.sessionID,
		Document:  configEditCandidate,
	})
	require.NoError(t, err)
	if result != nil {
		assert.Empty(t, result.GetRefusal())
	}

	pending, err := h.mgr.applier.Ops().LoadPending()
	require.NoError(t, err)
	require.NotNil(t, pending)
	assert.Equal(t, h.sessionID, pending.SessionID)

	return "Config applied — the daemon restarts to load it."
}
