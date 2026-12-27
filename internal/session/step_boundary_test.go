package session

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/sessionprompt"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
	"github.com/pilat/coagent/internal/transcript"
)

func TestBoundary_LastResultMakesTheSessionActive(t *testing.T) {
	for _, tc := range []struct {
		name    string
		toolID  string
		compact bool
	}{
		{name: "producer result", toolID: tool.IDTask},
		{name: "sleep interrupted by compact", toolID: tool.IDSleep, compact: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, s, commits := newWaitingBoundaryFixture(t, tc.toolID)
			input := sessionstore.Input{
				SessionID: s.id, Source: sessionwire.InputSourceCallResult, Content: "producer finished",
				Attributes: map[string]any{"call_id": "wait-1", "tool_id": tc.toolID},
			}
			if tc.compact {
				input.Source = sessionwire.InputSourceUser
				input.Content = "/compact"
				input.Attributes = nil
			}
			_, err := store.Enqueue(t.Context(), input)
			require.NoError(t, err)
			client := &loopScriptLLM{onCall: func(n int, _ []llmwire.Message) (*llmwire.Response, error) {
				if n == 1 {
					record, loadErr := store.GetSession(t.Context(), s.id)
					require.NoError(t, loadErr)
					assert.Equal(
						t,
						sessionwire.SessionStatusActive,
						record.Status,
						"the result and active status commit together",
					)
				}
				return textResponse("done"), nil
			}}
			s.model = client
			result, err := s.Run(t.Context())
			require.NoError(t, err)
			assert.False(t, result.Suspended)
			assert.Positive(t, client.calls)
			require.Len(t, commits.results, 1)
			require.NotNil(t, commits.results[0].State.Status, "the boundary itself records active")
			assert.Equal(t, sessionwire.SessionStatusActive, *commits.results[0].State.Status)
		})
	}
}

func TestBoundary_AnEarlierResultLeavesTheSessionWaiting(t *testing.T) {
	store, s, commits := newWaitingBoundaryFixture(t, tool.IDTask, tool.IDTask)
	_, err := store.Enqueue(t.Context(), sessionstore.Input{
		SessionID: s.id, Source: sessionwire.InputSourceCallResult, Content: "first producer finished",
		Attributes: map[string]any{"call_id": "wait-1", "tool_id": tool.IDTask},
	})
	require.NoError(t, err)
	client := &loopScriptLLM{}
	s.model = client
	result, err := s.Run(t.Context())
	require.NoError(t, err)
	assert.True(t, result.Suspended)
	assert.Zero(t, client.calls)
	require.Len(t, commits.results, 1)
	assert.Nil(t, commits.results[0].State.Status, "another producer still owns a call")
	record, err := store.GetSession(t.Context(), s.id)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.SessionStatusSuspended, record.Status)
}

func TestRun_BoundarySettlesCallsBeforeContinuation(t *testing.T) {
	for _, tc := range []struct {
		name, toolID, result string
		producerReplied      bool
	}{
		{name: "producer result", toolID: tool.IDTask, result: "configuration applied", producerReplied: true},
		{name: "interrupted sleep", toolID: tool.IDSleep, result: sleepInterruptedMessage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, store, id := newAttachmentsStore(t)
			ctx := t.Context()
			assistant := asst("", call("owned-call", tc.toolID))
			stored, err := storedMessage(&assistant)
			require.NoError(t, err)
			_, err = store.Commit(ctx, sessionwire.Commit{
				SessionID: id,
				Messages: []*transcript.Message{
					{Role: llmwire.RoleUser, Content: "original request"}, stored,
				},
			})
			require.NoError(t, err)

			if tc.producerReplied {
				_, err = store.Enqueue(ctx, sessionstore.Input{
					SessionID: id, Source: sessionwire.InputSourceCallResult, Content: tc.result,
					Attributes: map[string]any{"call_id": "owned-call", "tool_id": tc.toolID},
				})
				require.NoError(t, err)
			}

			followup, err := store.Enqueue(ctx, sessionstore.Input{
				SessionID: id, Source: sessionwire.InputSourceUser, Content: "continue with the followup",
			})
			require.NoError(t, err)
			record, err := store.GetSession(ctx, id)
			require.NoError(t, err)
			counter := &countingTool{id: tc.toolID}
			registry := tool.NewRegistry()
			registry.Register(counter)
			prompt := sessionprompt.NewBuilder("stable", "")
			prompt.Todos = todo.New()
			client := &loopScriptLLM{onCall: func(n int, messages []llmwire.Message) (*llmwire.Response, error) {
				if n == 1 {
					assertBoundaryContinuationOrder(t, messages, tc.result)
					rows, loadErr := store.LoadActiveMessages(ctx, id)
					require.NoError(t, loadErr)
					require.Len(t, rows, 5, "provider sees the committed boundary before answering")
					var durable []llmwire.Message
					for _, row := range rows {
						durable = append(durable, llmwire.Message{
							Role: row.Role, Content: row.Content, ToolCallID: row.ToolCallID,
						})
					}
					assertBoundaryContinuationOrder(t, durable, tc.result)
				}

				return textResponse("done"), nil
			}}
			s, err := New(ctx, Input{
				Record:             record,
				Model:              client,
				ModelFacts:         ModelFacts{ID: record.Model},
				Loader:             loader.New(),
				Registry:           registry,
				Prompt:             prompt,
				Store:              store,
				OutputEnabled:      true,
				ExternalCalls:      map[string]string{"owned-call": tc.toolID},
				BackgroundSnapshot: "active background producer snapshot",
			})
			require.NoError(t, err)
			result, err := s.Run(ctx)
			require.NoError(t, err)
			assert.Equal(t, "done", result.Final)
			assert.Equal(t, 2, client.calls, "boundary settlement needs no intervening model turn")
			assert.Zero(t, counter.runs.Load(), "the persisted call never executes again")
			pending, err := store.ListPending(ctx, id)
			require.NoError(t, err)
			assert.Empty(t, pending)
			var results, accepted int
			require.NoError(t, db.QueryRowContext(ctx,
				`SELECT count(*) FROM messages WHERE session_id = ? AND role = 'tool' AND tool_call_id = ?`,
				id, "owned-call").Scan(&results))
			assert.Equal(t, 1, results)
			require.NoError(t, db.QueryRowContext(ctx,
				`SELECT count(*) FROM session_inbox WHERE id = ? AND state = 'accepted'`,
				followup.Input.ID).Scan(&accepted))
			assert.Equal(t, 1, accepted)
		})
	}
}

func TestRun_ExternalCallOwnership(t *testing.T) {
	for _, tc := range []struct {
		name, resultTool string
		resolved         bool
	}{
		{name: "producer has not replied"},
		{name: "wrong producer result", resultTool: tool.IDSleep},
		{name: "exact producer result", resultTool: tool.IDTask, resolved: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, store, id := newAttachmentsStore(t)
			transcriptRows := []llmwire.Message{
				usr("change configuration"),
				asst("", call("apply-1", tool.IDTask)),
				asst("", call("newer-event", "process_event")),
				{
					Role:       llmwire.RoleTool,
					ToolCallID: "newer-event",
					ToolName:   "process_event",
					Content:    "process finished",
				},
			}
			var rows []*transcript.Message
			for i := range transcriptRows {
				row, err := storedMessage(&transcriptRows[i])
				require.NoError(t, err)
				rows = append(rows, row)
			}
			_, err := store.Commit(t.Context(), sessionwire.Commit{SessionID: id, Messages: rows})
			require.NoError(t, err)
			if tc.resultTool != "" {
				_, err = store.Enqueue(
					t.Context(),
					sessionstore.Input{
						SessionID:  id,
						Source:     sessionwire.InputSourceCallResult,
						Content:    "applied",
						Attributes: map[string]any{"call_id": "apply-1", "tool_id": tc.resultTool},
					},
				)
				require.NoError(t, err)
			}
			record, err := store.GetSession(t.Context(), id)
			require.NoError(t, err)
			counter := &countingTool{id: tool.IDTask}
			reg := tool.NewRegistry()
			reg.Register(counter)
			prompt := sessionprompt.NewBuilder("stable", "")
			prompt.Todos = todo.New()
			client := &loopScriptLLM{responses: []*llmwire.Response{textResponse("done"), textResponse("confirmed")}}
			s, err := New(
				t.Context(),
				Input{
					Record:        record,
					Model:         client,
					ModelFacts:    ModelFacts{ID: record.Model},
					Loader:        loader.New(),
					Registry:      reg,
					Prompt:        prompt,
					Store:         store,
					ExternalCalls: map[string]string{"apply-1": tool.IDTask},
					OutputEnabled: true,
				},
			)
			require.NoError(t, err)
			result, err := s.Run(t.Context())
			require.NoError(t, err)
			assert.Zero(t, counter.runs.Load(), "an owned call never executes again")
			if tc.resolved {
				assert.False(t, result.Suspended)
				assert.Equal(t, "done", result.Final)
				assert.Equal(t, 2, client.calls)
			} else {
				assert.True(t, result.Suspended)
				assert.Zero(t, client.calls)
			}
			pending, err := store.ListPending(t.Context(), id)
			require.NoError(t, err)
			assert.Empty(t, pending)
			messages := s.ms.getMessages()
			var exactResults int
			for _, row := range messages {
				if row.Role == llmwire.RoleTool && row.ToolCallID == "apply-1" {
					exactResults++
					assert.Equal(t, "applied", row.Content)
				}
			}
			assert.Equal(t, map[bool]int{false: 0, true: 1}[tc.resolved], exactResults)
		})
	}
}

// "Call it as the only tool" made a model skip reading the state it had to
// preserve; preparatory calls in earlier responses must stay allowed.
func TestActivationInstruction_AllowsPreparationButIsolatesTheMutation(t *testing.T) {
	t.Parallel()

	text := activationInstruction([]string{tool.IDConfigEdit}, "/config")

	assert.Contains(t, text, "authorizes config_edit to handle /config")
	assert.Contains(t, text, "Earlier responses in this turn may use other tools to gather what config_edit needs")
	assert.Contains(t, text, "the response that calls config_edit must contain no other tool call")
	assert.Contains(t, text, "No change has occurred until the host emits its receipt")
	assert.NotContains(t, text, "%!")

	shared := activationInstruction([]string{tool.IDConfigEdit, tool.IDMCPAdd}, "/config")
	assert.Contains(t, shared, "authorizes one of config_edit, mcp_add to handle /config")
	assert.Contains(t, shared, "the response that calls one of config_edit, mcp_add must contain no other tool call")
}

func TestBoundaryActivationRequiresHumanInput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source sessionwire.InputSource
		root   bool
		human  bool
	}{
		{"user", sessionwire.InputSourceUser, true, true},
		{"agent", sessionwire.InputSourceAgent, true, false},
		{"schedule", sessionwire.InputSourceSchedule, true, false},
		{"process", sessionwire.InputSourceProcess, true, false},
		{"subagent", sessionwire.InputSourceSubagent, true, false},
		{"non-root user", sessionwire.InputSourceUser, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			db, store, s := newBoundaryFixture(t, nil)
			if !tc.root {
				parent := s.id
				child := sessionstoretest.BareRoot(t, db, s.projectID, "model", "", nil)
				_, err := db.ExecContext(
					t.Context(),
					"UPDATE sessions SET parent_id = ?, root_id = ? WHERE id = ?",
					parent,
					parent,
					child,
				)
				require.NoError(t, err)
				protocol := newProtocolSessionStore(t, store, child)
				s.id = child
				s.parentID = parent
				s.rootID = parent
				s.store = protocol
				s.ms = newMessageStore(protocol, child)
			}
			s.outputEnabled = tc.root
			s.registry.Register(builtin.NewConfigEdit(s.id, nil))
			require.NoError(t, s.prepareRun(t.Context()))
			input, err := store.Enqueue(t.Context(), sessionstore.Input{
				SessionID:  s.id,
				Source:     tc.source,
				Content:    "/config x",
				Attributes: map[string]any{},
			})
			require.NoError(t, err)
			batch := s.newBoundaryBatch()
			_, err = s.acceptBoundaryText(t.Context(), &runState{}, batch, input.Input, "/config")
			require.NoError(t, err)
			require.Len(t, batch.commit.Messages, 1)
			content := batch.commit.Messages[0].Content
			assert.Contains(t, content, "/config x")
			assert.Empty(t, s.openCommand, "authority starts only after acceptance commits")
			_, err = s.commitBoundaryBatch(t.Context(), &runState{}, batch, 1)
			require.NoError(t, err)
			if tc.human {
				assert.Contains(t, content, "[Host activation")
				assert.Equal(t, "/config", s.openCommand)
			} else {
				assert.NotContains(t, content, "[Host activation")
				assert.Empty(t, s.openCommand)
			}
		})
	}
}

func TestBoundaryActivationSurvivesAStaleCallResult(t *testing.T) {
	_, store, s := newBoundaryFixture(t, []llmwire.Message{
		usr("earlier task"), asst("", call("old-task", tool.IDTask)), toolRes("old-task"), asst("done"),
	})
	s.registry.Register(builtin.NewConfigEdit(s.id, nil))
	require.NoError(t, s.prepareRun(t.Context()))
	_, err := store.Enqueue(t.Context(), sessionstore.Input{
		SessionID: s.id, Source: sessionwire.InputSourceUser, Content: "/config x",
	})
	require.NoError(t, err)
	_, err = s.boundaryStep(t.Context(), &runState{})
	require.NoError(t, err)
	command := s.openCommand
	require.NotEmpty(t, command)
	_, err = store.Enqueue(t.Context(), sessionstore.Input{
		SessionID: s.id, Source: sessionwire.InputSourceCallResult, Content: "late child result",
		Attributes: map[string]any{"call_id": "old-task", "tool_id": tool.IDTask},
	})
	require.NoError(t, err)
	_, err = store.Enqueue(t.Context(), sessionstore.Input{
		SessionID: s.id, Source: sessionwire.InputSourceUser, Content: "wait for the command",
	})
	require.NoError(t, err)
	_, err = s.boundaryStep(t.Context(), &runState{})
	require.NoError(t, err)
	assert.Equal(t, command, s.openCommand)
	pending, err := store.ListPending(t.Context(), s.id)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, "wait for the command", pending[0].RawContent)
}

func TestRunBoundaryScopesHumanInput(t *testing.T) {
	db, store, s := newBoundaryFixture(t, []llmwire.Message{usr("history"), asst("answer")})
	r := &runState{}
	human, err := store.Enqueue(t.Context(), sessionstore.Input{
		SessionID: s.id, Source: sessionwire.InputSourceUser, Content: "current",
	})
	require.NoError(t, err)
	accepted, err := s.boundaryStep(t.Context(), r)
	require.NoError(t, err)
	require.True(t, accepted)
	var humanMessage int64
	require.NoError(t, db.QueryRowContext(t.Context(),
		`SELECT accepted_message_id FROM session_inbox WHERE id = ?`, human.Input.ID).Scan(&humanMessage))
	require.Positive(t, humanMessage)
	event, err := store.Enqueue(t.Context(), sessionstore.Input{
		SessionID: s.id, Source: sessionwire.InputSourceAgent, Content: "mid-run event",
	})
	require.NoError(t, err)
	accepted, err = s.boundaryStep(t.Context(), r)
	require.NoError(t, err)
	require.True(t, accepted)
	var eventMessage int64
	require.NoError(t, db.QueryRowContext(t.Context(),
		`SELECT accepted_message_id FROM session_inbox WHERE id = ?`, event.Input.ID).Scan(&eventMessage))
	assert.Greater(t, eventMessage, humanMessage)
	accepted, err = s.boundaryStep(t.Context(), &runState{})
	require.NoError(t, err)
	assert.False(t, accepted)
	rows, err := store.LoadActiveMessages(t.Context(), s.id)
	require.NoError(t, err)
	require.Len(t, rows, 4)
	assert.Equal(t, humanMessage, rows[2].ID)
	assert.Contains(t, rows[2].Content, "current")
	assert.Equal(t, eventMessage, rows[3].ID)
	assert.Contains(t, rows[3].Content, "mid-run event")
}

func TestBoundaryNonHumanSlashTextReachesTheModelVerbatim(t *testing.T) {
	for _, source := range []sessionwire.InputSource{
		sessionwire.InputSourceAgent, sessionwire.InputSourceProcess, sessionwire.InputSourceSubagent,
	} {
		for _, content := range []string{
			"/help", "/status", "/schedules", "/compact keep the todos", "/skill review now", "/skill nosuch", "/stop",
		} {
			t.Run(string(source)+content, func(t *testing.T) {
				db, store, s := newBoundaryFixture(t, []llmwire.Message{usr("history"), asst("answer")})
				s.loader.RegisterSkill(&loader.Skill{
					Name: "review", Description: "Review changes", DisableModelInvocation: true,
					Content: "Review $ARGUMENTS carefully.",
				})
				input, err := store.Enqueue(t.Context(), sessionstore.Input{
					SessionID: s.id, Source: source, Content: content,
				})
				require.NoError(t, err)
				accepted, err := s.boundaryStep(t.Context(), &runState{})
				require.NoError(t, err)
				assert.True(t, accepted)
				var state string
				var messageID sql.NullInt64
				require.NoError(t, db.QueryRowContext(t.Context(),
					`SELECT state, accepted_message_id FROM session_inbox WHERE id = ?`,
					input.Input.ID).Scan(&state, &messageID))
				assert.Equal(t, "accepted", state)
				assert.Positive(t, messageID.Int64)
				rows, err := store.LoadActiveMessages(t.Context(), s.id)
				require.NoError(t, err)
				require.NotEmpty(t, rows)
				assert.Contains(t, rows[len(rows)-1].Content, content)
				assert.NotContains(t, rows[len(rows)-1].Content, "<skill>")
				assert.False(t, s.pendingCompaction)
				pending, err := store.ListPending(t.Context(), s.id)
				require.NoError(t, err)
				assert.Empty(t, pending)
			})
		}
	}
}

func TestBoundarySlashBarrierIsHumanOnly(t *testing.T) {
	for _, source := range []sessionwire.InputSource{sessionwire.InputSourceAgent, sessionwire.InputSourceUser} {
		t.Run(string(source), func(t *testing.T) {
			db, store, s := newBoundaryFixture(t, []llmwire.Message{usr("history"), asst("answer")})
			for _, content := range []string{"first note", "/help me"} {
				_, err := store.Enqueue(t.Context(), sessionstore.Input{
					SessionID: s.id, Source: source, Content: content,
				})
				require.NoError(t, err)
			}
			accepted, err := s.boundaryStep(t.Context(), &runState{})
			require.NoError(t, err)
			assert.True(t, accepted)
			var acceptedCount int
			require.NoError(t, db.QueryRowContext(t.Context(),
				`SELECT count(*) FROM session_inbox WHERE session_id = ? AND state = 'accepted'`,
				s.id).Scan(&acceptedCount))
			pending, err := store.ListPending(t.Context(), s.id)
			require.NoError(t, err)
			if source == sessionwire.InputSourceUser {
				assert.Equal(t, 1, acceptedCount)
				require.Len(t, pending, 1)
				assert.Equal(t, "/help me", pending[0].RawContent)
			} else {
				assert.Equal(t, 2, acceptedCount)
				assert.Empty(t, pending)
			}
		})
	}
}

func TestBoundarySentMessageCarriesSenderProvenance(t *testing.T) {
	for _, kind := range []string{"title", "untitled", "followup"} {
		t.Run(kind, func(t *testing.T) {
			_, store, s := newBoundaryFixture(t, []llmwire.Message{usr("history"), asst("answer")})
			attrs := map[string]any{}
			line := "[Message from coagent session #12 — written by that session's agent, not by the human]"
			if kind != "followup" {
				attrs["sender_session_id"] = 12
				attrs["sender_name"] = "coagent · fix flaky tests"
			}
			if kind == "title" {
				attrs["sender_title"] = "fix flaky tests"
				line = "[Message from coagent session #12 \"fix flaky tests\" — written by that session's agent, not by the human]"
			}
			_, err := store.Enqueue(t.Context(), sessionstore.Input{
				SessionID: s.id,
				Source:    sessionwire.InputSourceAgent, Content: "hello", Attributes: attrs,
			})
			require.NoError(t, err)
			_, err = s.boundaryStep(t.Context(), &runState{})
			require.NoError(t, err)
			messages, err := store.LoadActiveMessages(t.Context(), s.id)
			require.NoError(t, err)
			outputs, err := store.ChatOutputs(t.Context(), s.id, 0, 100)
			require.NoError(t, err)
			if kind == "followup" {
				assert.NotContains(t, messages[len(messages)-1].Content, "[Message from")
				assert.Empty(t, outputs)
			} else {
				assert.Contains(t, messages[len(messages)-1].Content, line+"\n\nhello")
				require.Len(t, outputs, 1)
				assert.Equal(t, "↪ from #12 coagent · fix flaky tests\n\nhello", outputs[0].Content)
			}
		})
	}
}
