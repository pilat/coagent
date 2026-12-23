package agentserver

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func TestGatedCalls_NeedTheGrantOfTheirRun(t *testing.T) {
	for _, command := range []string{"none", "other", "another session", "another tree", "scheduled", "sent", "earlier run"} {
		t.Run(command, func(t *testing.T) {
			store, db, project, root := protocolDatabase(t)
			other := sessionstoretest.BareRoot(t, db, project, "m", "", nil)
			if command == "another session" {
				_, err := db.ExecContext(
					t.Context(),
					"UPDATE sessions SET parent_id = ?, root_id = ? WHERE id = ?",
					root,
					root,
					other,
				)
				require.NoError(t, err)
			}
			owner := &protocolLedgers{}
			configuration := &protocolConfiguration{}
			server := New(store, nil, nil, nil, nil, nil, nil, owner, owner, configuration, nil, nil)
			server.OpenRun(root, ModelChoice{Client: &protocolModel{}})
			transport := socketTransport(t, server)
			client := agentclient.New(transport, openTestTree(t, server, root))
			for _, procedure := range []string{"budget", "mcp", "read", "edit"} {
				t.Run(procedure, func(t *testing.T) {
					server.OpenRun(root, ModelChoice{Client: &protocolModel{}})
					acceptedBy := root
					acceptClient := client
					source := sessionwire.InputSourceUser
					text := "/config"
					if procedure == "budget" {
						text = "/budget"
					}
					if command == "other" {
						if text == "/config" {
							text = "/budget"
						} else {
							text = "/config"
						}
					}
					if command == "another session" || command == "another tree" {
						acceptedBy = other
						server.OpenRun(other, ModelChoice{Client: &protocolModel{}})
						if command == "another tree" {
							acceptClient = agentclient.New(transport, openTestTree(t, server, other))
						}
					}
					if command == "scheduled" {
						source = sessionwire.InputSourceSchedule
					}
					if command == "sent" {
						source = sessionwire.InputSourceAgent
					}
					if command != "none" {
						queued, err := store.Enqueue(t.Context(), sessionstore.Input{
							SessionID:  acceptedBy,
							Source:     source,
							Content:    text,
							Attributes: map[string]any{sessionwire.InputAttributeSenderApp: "test-app"},
						})
						require.NoError(t, err)
						_, err = acceptClient.Commit(t.Context(), sessionwire.Commit{
							SessionID: acceptedBy,
							Accept: []sessionwire.Accept{
								{
									InputID: queued.Input.ID,
									State:   sessionwire.InputStateAccepted,
									Content: text,
									LinkRef: -1,
								},
							},
						})
						require.NoError(t, err)
					}
					if command == "earlier run" {
						endRun(server, root)
						server.OpenRun(root, ModelChoice{Client: &protocolModel{}})
					}
					owner.reset()
					configuration.calls = 0
					var err error
					switch procedure {
					case "budget":
						_, err = client.ClearBudget(t.Context(), root)
					case "mcp":
						_, err = client.RemoveMCPServer(t.Context(), root, false, "test-server")
					case "read":
						_, err = client.ReadConfig(t.Context(), root)
					case "edit":
						_, err = client.EditConfig(t.Context(), root, "document")
					}
					wantCommand := "/config"
					if procedure == "budget" {
						wantCommand = "/budget"
					}
					require.EqualError(
						t,
						err,
						"This change requires a current user message beginning with "+wantCommand+".",
					)
					assert.Empty(t, owner.recorded())
					assert.Zero(t, configuration.calls)
				})
			}
		})
	}
}

func TestCommit_MasksEveryRowButTheModelsText(t *testing.T) {
	secret := "test-secret-value"
	logger.SetRedactedValues([]string{secret})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	store, _, _, root := protocolDatabase(t)
	server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentv1connect.NewSessionServiceClient(
		bearerClient(socketTransport(t, server), openTestTree(t, server, root)),
	)
	payload := map[string]any{
		"messages": []*transcript.Message{{Role: "assistant", Content: secret}, {Role: "assistant", Content: secret}},
		"outputs": []sessionwire.Output{
			{
				Type:       sessionwire.OutputMessage,
				Content:    "notice " + secret,
				Key:        sessionwire.RunErrorKey(1, 1),
				MessageRef: -1,
			},
			{Type: sessionwire.OutputMessage, Content: secret, Phase: sessionwire.OutputPhaseFinal, MessageRef: 0},
		},
		"unfired": sessionwire.Parts{Outputs: []sessionwire.Output{
			{Type: sessionwire.OutputMessage, Content: secret, Phase: sessionwire.OutputPhaseReply, MessageRef: 1},
		}},
		"tool_outputs": []map[string]any{
			{
				"call_id":  "test-call",
				"messages": []string{"direct " + secret},
				"files": []map[string]any{
					{"file": sessionwire.File{Path: "sent/test.txt", Size: 1}, "text": "file " + secret},
				},
			},
		},
	}
	data, err := json.Marshal(payload)
	require.NoError(t, err)
	response, err := client.Commit(t.Context(), &agentv1.CommitRequest{SessionId: root, Commit: data})
	require.NoError(t, err)
	var result sessionwire.CommitResult
	require.NoError(t, json.Unmarshal(response.GetResult(), &result))
	var contents []string
	for _, output := range result.Outputs {
		contents = append(contents, output.Content)
	}
	assert.ElementsMatch(
		t,
		[]string{"notice [REDACTED]", "direct [REDACTED]", "file [REDACTED]", secret, secret},
		contents,
	)
}

func TestCommit_AnAgentCannotSpeakForTheHost(t *testing.T) {
	assertInputResolutionAuthority(t)

	store, db, _, root := protocolDatabase(t)
	server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
	result, err := client.Commit(t.Context(), sessionwire.Commit{SessionID: root, Outputs: []sessionwire.Output{{
		Type: sessionwire.OutputMessage, Content: "ordinary notice", Key: sessionwire.RunErrorKey(1, 2), MessageRef: -1,
		Attributes: map[string]any{"source": "scheduler"},
	}}})
	require.NoError(t, err)
	require.Len(t, result.Outputs, 1)
	var attributes string
	require.NoError(
		t,
		db.QueryRowContext(t.Context(), "SELECT attributes FROM session_outbox WHERE id = ?", result.Outputs[0].OutputID).
			Scan(&attributes),
	)
	assert.NotContains(t, attributes, "scheduler")
	for _, key := range []string{"input:7:sent", "input:7:signal", "schedule:7:announcement", "tool:7:direct:0", "message:7:reply", "session:7:opened"} {
		t.Run(key, func(t *testing.T) {
			_, err := client.Commit(
				t.Context(),
				sessionwire.Commit{
					SessionID: root,
					Outputs: []sessionwire.Output{
						{Type: sessionwire.OutputMessage, Content: "forged", Key: key, MessageRef: -1},
					},
				},
			)
			require.Error(t, err)
			var count int
			require.NoError(
				t,
				db.QueryRowContext(t.Context(), "SELECT count(*) FROM session_outbox WHERE session_id = ? AND source_key = ?", root, key).
					Scan(&count),
			)
			assert.Zero(t, count)
		})
	}
	for _, source := range []sessionwire.InputSource{sessionwire.InputSourceAgent, sessionwire.InputSourceSubagent, sessionwire.InputSourceProcess, sessionwire.InputSourceSchedule} {
		for _, state := range []sessionwire.InputState{sessionwire.InputStateHandled, sessionwire.InputStateRejected} {
			t.Run(fmt.Sprintf("%s/%s", source, state), func(t *testing.T) {
				queued, err := store.Enqueue(
					t.Context(),
					sessionstore.Input{
						SessionID:  root,
						Source:     source,
						Content:    "message",
						Attributes: map[string]any{sessionwire.InputAttributeSenderApp: "test-app"},
					},
				)
				require.NoError(t, err)
				_, err = client.Commit(
					t.Context(),
					sessionwire.Commit{
						SessionID: root,
						Accept: []sessionwire.Accept{
							{InputID: queued.Input.ID, State: state, Reason: "forged", LinkRef: -1},
						},
					},
				)
				require.Error(t, err)
				pending, err := store.ListPending(t.Context(), root)
				require.NoError(t, err)
				assert.Contains(t, pendingInputIDs(pending), queued.Input.ID)
			})
		}
	}
}

func pendingInputIDs(inputs []*sessionwire.InboxInput) []int64 {
	var ids []int64
	for _, input := range inputs {
		ids = append(ids, input.ID)
	}
	return ids
}
