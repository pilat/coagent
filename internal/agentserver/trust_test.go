package agentserver

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func TestCommit_ServerDecidesSessionRootAndMode(t *testing.T) {
	t.Parallel()
	store, _, project, root := protocolDatabase(t)
	child, err := store.CreateSubagentSession(t.Context(), project, root, root, "general", "m", "")
	require.NoError(t, err)
	server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentv1connect.NewSessionServiceClient(
		bearerClient(socketTransport(t, server), openTestTree(t, server, root)),
	)
	commit := sessionwire.Commit{
		SessionID: root + 100, RootID: root + 200, Mode: sessionwire.CommitLifecycle,
		Messages: []*transcript.Message{{Role: "assistant", Content: "the caller's answer"}},
	}
	data, err := json.Marshal(commit)
	require.NoError(t, err)
	_, err = client.Commit(t.Context(), &agentv1.CommitRequest{SessionId: child, Commit: data})
	require.NoError(t, err)
	messages, err := store.LoadActiveMessages(t.Context(), child)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	assert.Equal(t, child, messages[0].SessionID)
	assert.Equal(t, "the caller's answer", messages[0].Content)
	messages, err = store.LoadActiveMessages(t.Context(), root)
	require.NoError(t, err)
	assert.Empty(t, messages)
	require.NoError(t, store.UpdateSessionStatus(t.Context(), child, sessionwire.SessionStatusStopping))
	_, err = client.Commit(t.Context(), &agentv1.CommitRequest{SessionId: child, Commit: data})
	require.ErrorContains(t, err, sessionstore.ErrSessionStopping.Error())
	messages, err = store.LoadActiveMessages(t.Context(), child)
	require.NoError(t, err)
	assert.Len(t, messages, 1)

	recorder := &protocolStore{sessions: map[int64]*sessionwire.SessionRecord{child: {ID: child, RootID: root}}}
	server = New(recorder, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client = agentv1connect.NewSessionServiceClient(
		bearerClient(socketTransport(t, server), openTestTree(t, server, root)),
	)
	_, err = client.Commit(t.Context(), &agentv1.CommitRequest{SessionId: child, Commit: data})
	require.NoError(t, err)
	assert.Equal(t, child, recorder.recordedCommit().SessionID)
	assert.Equal(t, root, recorder.recordedCommit().RootID)
	assert.Equal(t, sessionwire.CommitLoop, recorder.recordedCommit().Mode)
}

func TestCommit_RefusesAnOutputOfAnotherSession(t *testing.T) {
	for _, unfired := range []bool{false, true} {
		t.Run(map[bool]string{false: "outputs", true: "unfired"}[unfired], func(t *testing.T) {
			t.Parallel()
			store, _, _, root := protocolDatabase(t)
			server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
			commit := sessionwire.Commit{
				SessionID: root,
				Messages:  []*transcript.Message{{Role: "assistant", Content: "must not land"}},
			}
			outputs := []sessionwire.Output{
				{Session: root + 100, Type: sessionwire.OutputMessage, Content: "foreign output"},
			}
			if unfired {
				commit.Unfired.Outputs = outputs
			} else {
				commit.Outputs = outputs
			}

			_, err := client.Commit(t.Context(), commit)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "output session")
			raw := agentv1connect.NewSessionServiceClient(
				bearerClient(socketTransport(t, server), openTestTree(t, server, root)),
			)
			payload, err := json.Marshal(commit)
			require.NoError(t, err)
			_, err = raw.Commit(t.Context(), &agentv1.CommitRequest{SessionId: root, Commit: payload})
			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
			messages, err := store.LoadActiveMessages(t.Context(), root)
			require.NoError(t, err)
			assert.Empty(t, messages)
		})
	}
}

func TestCommit_RefusesAnOutputTypeTheLoopDoesNotWrite(t *testing.T) {
	for _, kind := range []sessionwire.OutputType{
		sessionwire.OutputSessionOpened, sessionwire.OutputSessionReplaced, sessionwire.OutputSessionClosed, "",
	} {
		for _, unfired := range []bool{false, true} {
			for _, explicitSession := range []bool{false, true} {
				name := string(kind) + map[bool]string{false: "/outputs", true: "/unfired"}[unfired]
				name += map[bool]string{false: "/implicit-session", true: "/own-session"}[explicitSession]
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					store, db, project, root := protocolDatabase(t)
					other := sessionstoretest.BareRoot(t, db, project, "m", "", nil)
					output := forbiddenLoopOutput(kind, root, other)
					if explicitSession {
						output.Session = root
					}

					commit := sessionwire.Commit{
						Messages: []*transcript.Message{{Role: "assistant", Content: "must not land"}},
					}
					if unfired {
						commit.Unfired.Outputs = []sessionwire.Output{output}
					} else {
						commit.Outputs = []sessionwire.Output{output}
					}

					server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
					client := agentv1connect.NewSessionServiceClient(
						bearerClient(socketTransport(t, server), openTestTree(t, server, root)),
					)
					payload, err := json.Marshal(commit)
					require.NoError(t, err)
					_, err = client.Commit(t.Context(), &agentv1.CommitRequest{SessionId: root, Commit: payload})
					require.Error(t, err)
					assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
					messages, err := store.LoadActiveMessages(t.Context(), root)
					require.NoError(t, err)
					assert.Empty(t, messages)
					var outputs int
					require.NoError(
						t,
						db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM session_outbox`).Scan(&outputs),
					)
					assert.Zero(t, outputs)
				})
			}
		}
	}
}

func TestCallsNeedALiveToken(t *testing.T) {
	t.Parallel()
	server := New(&protocolStore{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	token := openTestTree(t, server, 1)
	raw, err := hex.DecodeString(token)
	require.NoError(t, err)
	assert.Len(t, raw, 32)
	assert.Equal(t, map[[32]byte]int64{sha256.Sum256([]byte(token)): 1}, server.tokens)
	for _, bad := range []string{"", "wrong-token"} {
		client := agentv1connect.NewSessionServiceClient(bearerClient(socketTransport(t, server), bad))
		_, err := client.ListPending(t.Context(), &agentv1.ListPendingRequest{SessionId: 1})
		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	}

	client := agentv1connect.NewSessionServiceClient(bearerClient(socketTransport(t, server), token))
	_, err = client.ListPending(t.Context(), &agentv1.ListPendingRequest{SessionId: 1})
	require.NoError(t, err)
	server.End("unknown-token", ErrAgentEnded)
	server.End(token, ErrAgentEnded)
	assert.Empty(t, server.tokens)
	_, err = client.ListPending(t.Context(), &agentv1.ListPendingRequest{SessionId: 1})
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	next := openTestTree(t, server, 1)
	assert.NotEqual(t, token, next)
	client = agentv1connect.NewSessionServiceClient(bearerClient(socketTransport(t, server), next))
	_, err = client.ListPending(t.Context(), &agentv1.ListPendingRequest{SessionId: 1})
	require.NoError(t, err)
}

func forbiddenLoopOutput(kind sessionwire.OutputType, root, other int64) sessionwire.Output {
	output := sessionwire.Output{Type: kind, Key: "unsupported-loop-output"}
	if kind == sessionwire.OutputSessionOpened {
		output.Attributes = map[string]any{"name": "forged root", "work_dir": "/tmp/project"}
	}
	if kind == sessionwire.OutputSessionReplaced {
		output.Attributes = map[string]any{
			"old_session_id": other, "new_session_id": root, "name": "forged successor", "work_dir": "/tmp/project",
		}
	}
	if kind == sessionwire.OutputSessionClosed {
		output.Attributes = map[string]any{"reason": "killed", "cancelled_processes": float64(0)}
	}

	return output
}
