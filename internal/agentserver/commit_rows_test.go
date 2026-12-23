package agentserver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

func TestCommit_AnswersComeFromTheStoredInput(t *testing.T) {
	for _, command := range []string{"/status", "/schedules"} {
		for _, stored := range []bool{false, true} {
			t.Run(command+map[bool]string{false: "/fallback", true: "/snapshot"}[stored], func(t *testing.T) {
				store, _, _, root := protocolDatabase(t)
				attributes := map[string]any{}
				if stored {
					attributes[strings.TrimPrefix(command, "/")] = "stored answer"
				}

				queued, err := store.Enqueue(t.Context(), sessionstore.Input{
					SessionID:  root,
					Source:     sessionwire.InputSourceUser,
					Content:    command,
					Attributes: attributes,
				})
				require.NoError(t, err)
				server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
				client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
				result, err := client.Commit(t.Context(), sessionwire.Commit{
					SessionID: root,
					Accept: []sessionwire.Accept{{
						InputID: queued.Input.ID,
						State:   sessionwire.InputStateHandled,
						Reason:  "command handled",
						Answer:  "agent answer",
						LinkRef: -1,
					}},
				})
				require.NoError(t, err)
				require.Len(t, result.Outputs, 1)
				want := "agent answer"
				if stored {
					want = "stored answer"
				}

				assert.Equal(t, want, result.Outputs[0].Content)
			})
		}
	}
}

func TestCommit_RendersTheTrailOfItsOwnStep(t *testing.T) {
	const registered = "made-up-trail-secret"
	logger.SetRedactedValues([]string{registered})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	for _, tc := range []struct {
		name       string
		text       string
		calls      []llmwire.ToolCall
		child      bool
		messageRef int
	}{
		{name: "blank", calls: []llmwire.ToolCall{{Name: "bash", Arguments: json.RawMessage(`{"command":"pwd"}`)}}},
		{name: "text", text: "working " + registered, calls: []llmwire.ToolCall{{Name: "websearch", Arguments: json.RawMessage(`{"query":"search"}`)}}},
		{name: "batch", calls: []llmwire.ToolCall{{Name: "batch", Arguments: json.RawMessage(`{"calls":[{"tool":"bash","params":{"command":"first"}},{"tool":"ls","params":{"path":"."}}]}`)}}},
		{name: "secret", calls: []llmwire.ToolCall{{Name: "bash", Arguments: json.RawMessage(`{"command":"made-up-trail-secret"}`)}}},
		{name: "clip", calls: []llmwire.ToolCall{{Name: "bash", Arguments: trailArguments(t, strings.Repeat("x", 75)+registered+" suffix")}}},
		{name: "subagent", child: true, calls: []llmwire.ToolCall{{Name: "bash", Arguments: json.RawMessage(`{"command":"pwd"}`)}}},
		{name: "second message", messageRef: 1, calls: []llmwire.ToolCall{{Name: "bash", Arguments: json.RawMessage(`{"command":"own step"}`)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, db, project, root := protocolDatabase(t)
			caller := root
			if tc.child {
				caller = sessionstoretest.BareRoot(t, db, project, "m", "", nil)
				_, err := db.ExecContext(
					t.Context(),
					"UPDATE sessions SET parent_id = ?, root_id = ? WHERE id = ?",
					root,
					root,
					caller,
				)
				require.NoError(t, err)
			}

			server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
			calls, err := json.Marshal(tc.calls)
			require.NoError(t, err)
			messages := []*transcript.Message{{Role: llmwire.RoleAssistant, Content: tc.text, ToolCalls: calls}}
			if tc.messageRef == 1 {
				decoy, err := json.Marshal(
					[]llmwire.ToolCall{{Name: "bash", Arguments: json.RawMessage(`{"command":"another step"}`)}},
				)
				require.NoError(t, err)
				messages = append([]*transcript.Message{{Role: llmwire.RoleAssistant, ToolCalls: decoy}}, messages...)
			}

			result, err := client.Commit(t.Context(), sessionwire.Commit{
				SessionID: caller,
				Messages:  messages,
				Unfired: sessionwire.Parts{Outputs: []sessionwire.Output{{
					Type:       sessionwire.OutputMessage,
					Content:    tc.text,
					Phase:      sessionwire.OutputPhaseReply,
					MessageRef: tc.messageRef,
				}}},
			})
			require.NoError(t, err)
			if tc.child {
				assert.Empty(t, result.Outputs)
				var count int
				require.NoError(
					t,
					db.QueryRowContext(t.Context(), "SELECT count(*) FROM session_outbox WHERE session_id = ?", caller).
						Scan(&count),
				)
				assert.Zero(t, count)
				return
			}

			require.Len(t, result.Outputs, 1)
			workDir, err := store.GetProjectWorkDir(t.Context(), project)
			require.NoError(t, err)
			messages, err = store.LoadActiveMessages(t.Context(), caller)
			require.NoError(t, err)
			require.Len(t, messages, tc.messageRef+1)
			var stored []llmwire.ToolCall
			require.NoError(t, json.Unmarshal(messages[tc.messageRef].ToolCalls, &stored))
			lines := tool.TrailLines(stored, workDir, logger.Redact)
			var rendered []string
			for _, line := range lines {
				text := "→ " + line.Name
				if line.Argument != "" {
					text += ": `" + line.Argument + "`"
				}

				rendered = append(rendered, text)
				assert.NotContains(t, line.Argument, registered)
			}

			want := strings.Join(rendered, "\n")
			if tc.text != "" {
				want = tc.text + "\n\n" + want
			}

			assert.Equal(t, want, result.Outputs[0].Content)
			assert.Equal(t, tc.text, messages[tc.messageRef].Content)
		})
	}
}

func TestCommit_CapsDirectOutputAfterMasking(t *testing.T) {
	const registered = "made-up-direct-secret"
	logger.SetRedactedValues([]string{registered})
	t.Cleanup(func() { logger.SetRedactedValues(nil) })
	store, _, _, root := protocolDatabase(t)
	server := New(store, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	client := agentclient.New(socketTransport(t, server), openTestTree(t, server, root))
	prefix := strings.Repeat("a", sessionwire.MaxDirectMessageBytes-len("[REDACTED]"))
	result, err := client.Commit(t.Context(), sessionwire.Commit{
		SessionID: root,
		ToolOutputs: []sessionwire.ToolOutput{{
			CallID:   "direct-call",
			Messages: []string{prefix + registered, "second", "third", "fourth", "fifth"},
		}},
	})
	require.NoError(t, err)
	require.Len(t, result.Outputs, sessionwire.MaxDirectMessages)
	assert.Equal(t, prefix+"[REDACTED]", result.Outputs[0].Content)
	assert.Equal(t, "second", result.Outputs[1].Content)
	assert.Equal(t, "third", result.Outputs[2].Content)
	assert.Equal(t, "[direct output truncated: 2 messages omitted]", result.Outputs[3].Content)
	for _, output := range result.Outputs {
		assert.True(t, output.PersistOnly)
	}
}

func trailArguments(t *testing.T, command string) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(map[string]string{"command": command})
	require.NoError(t, err)

	return data
}
