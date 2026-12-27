package sessionstore

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func TestCommit_Parts(t *testing.T) {
	for _, name := range []string{"accept and receipt", "resolutions", "linked acceptance", "messages and retry", "tool result replay", "replace", "state", "candidate CAS", "outputs and replay", "unfired", "budget suppression", "budget hidden candidate", "budget rejected attempt", "rollback", "lifecycle fence", "keyless outputs", "host keyless outputs", "reset context", "final content", "call pending"} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			store, db, projectID := newTestStore(t)
			attrs := map[string]any{}
			root := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", attrs)
			step := sessionwire.Commit{SessionID: root, At: time.Now().UTC()}
			switch name {
			case "accept and receipt":
				input, enqueueErr := store.Enqueue(
					ctx,
					Input{SessionID: root, Source: sessionwire.InputSourceUser, Content: "task"},
				)
				require.NoError(t, enqueueErr)
				step.Accept = []sessionwire.Accept{
					{
						InputID:    input.Input.ID,
						State:      sessionwire.InputStateAccepted,
						Content:    "prepared task",
						SkillName:  "example",
						LinkRef:    -1,
						ModelBound: true,
					},
				}
				first, commitErr := store.Commit(ctx, step)
				require.NoError(t, commitErr)
				require.Len(t, first.MessageIDs, 1)
				require.Len(t, first.Outputs, 1)
				assert.Equal(t, "🔧 Activated skill: example", first.Outputs[0].Content)
				assertInputState(t, db, input.Input.ID, sessionwire.InputStateAccepted)
				replay, replayErr := store.Commit(ctx, step)
				require.ErrorIs(t, replayErr, sessionwire.ErrInputResolved)
				assert.Nil(t, replay)
				var messages, outputs int
				require.NoError(
					t,
					db.QueryRowContext(ctx, `SELECT COUNT(*) FROM messages WHERE session_id = ?`, root).
						Scan(&messages),
				)
				require.NoError(
					t,
					db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_outbox WHERE session_id = ?`, root).
						Scan(&outputs),
				)
				assert.Equal(t, 1, messages)
				assert.Equal(t, 1, outputs)
				record, readErr := store.GetSession(ctx, root)
				require.NoError(t, readErr)
				assert.Equal(t, int64(1), record.ModelInputGeneration)
				return
			case "resolutions":
				for _, state := range []sessionwire.InputState{sessionwire.InputStateHandled, sessionwire.InputStateRejected, sessionwire.InputStateCancelled} {
					input, enqueueErr := store.Enqueue(
						ctx,
						Input{SessionID: root, Source: sessionwire.InputSourceUser, Content: "command"},
					)
					require.NoError(t, enqueueErr)
					step.Accept = append(
						step.Accept,
						sessionwire.Accept{InputID: input.Input.ID, State: state, Reason: "resolved", LinkRef: -1},
					)
				}
			case "linked acceptance":
				input, enqueueErr := store.Enqueue(
					ctx,
					Input{
						SessionID:   root,
						Source:      sessionwire.InputSourceSchedule,
						Content:     "scheduled",
						DeliveryKey: "tick",
					},
				)
				require.NoError(t, enqueueErr)
				step.Messages = []*transcript.Message{
					{Role: "assistant", ToolCalls: commitToolCalls(t, "tick", "schedule")},
					{Role: "tool", ToolCallID: "tick", ToolName: "schedule", Content: "scheduled"},
				}
				step.Accept = []sessionwire.Accept{
					{InputID: input.Input.ID, State: sessionwire.InputStateAccepted, LinkRef: 1, ModelBound: true},
				}
			case "messages and retry":
				step.Messages = []*transcript.Message{
					{
						Role:           "assistant",
						Content:        "partial",
						CostUSD:        .25,
						FinishType:     "length",
						RejectedReason: sessionwire.RejectedReasonOutputLength,
						Usage:          []byte(`{"completionTokens":4}`),
					},
				}
				step.Unfired.Messages = []*transcript.Message{
					{Role: "user", Content: sessionwire.OutputLengthRecoveryPrompt},
				}
			case "call pending":
				_, writeErr := store.Commit(
					ctx,
					sessionwire.Commit{
						SessionID: root,
						Messages: []*transcript.Message{
							{Role: "assistant", ToolCalls: commitToolCalls(t, "sleep-call", "sleep")},
						},
					},
				)
				require.NoError(t, writeErr)
				store = testStore(db)
				pending, pendingErr := store.CallPending(ctx, root, "sleep-call")
				require.NoError(t, pendingErr)
				assert.True(t, pending)
				pending, pendingErr = store.CallPending(ctx, root, "wrong-call")
				require.NoError(t, pendingErr)
				assert.False(t, pending)
				_, writeErr = store.Commit(
					ctx,
					sessionwire.Commit{
						SessionID: root,
						ToolResults: []*transcript.Message{
							{Role: "tool", ToolCallID: "sleep-call", ToolName: "sleep", Content: "awake"},
						},
					},
				)
				require.NoError(t, writeErr)
				store = testStore(db)
				pending, pendingErr = store.CallPending(ctx, root, "sleep-call")
				require.NoError(t, pendingErr)
				assert.False(t, pending)
				return
			case "tool result replay":
				step.ToolResults = []*transcript.Message{
					{Role: "tool", ToolCallID: "call", ToolName: "read", Content: "interrupted", ToolError: true},
				}
				first, commitErr := store.Commit(ctx, step)
				require.NoError(t, commitErr)
				replay, replayErr := store.Commit(ctx, step)
				require.NoError(t, replayErr)
				assert.Equal(t, first.MessageIDs, replay.MessageIDs)
				messages, readErr := store.LoadActiveMessages(ctx, root)
				require.NoError(t, readErr)
				require.Len(t, messages, 1)
				assert.True(t, messages[0].ToolError)
				return
			case "replace":
				ids, insertErr := appendMessages(ctx, store,
					root,
					[]*transcript.Message{{Role: "user", Content: "task"}, {Role: "assistant", Content: "long work"}},
				)
				require.NoError(t, insertErr)
				step.Replace = &sessionwire.Replace{
					HeadIDs: ids,
					Entries: []sessionwire.CompactionEntry{
						{Message: &transcript.Message{Role: "user", Content: "summary"}},
					},
				}
			case "state":
				step.State = sessionwire.StatePatch{
					Iteration:       new(3),
					Status:          new(sessionwire.SessionStatusCompleted),
					TodoItems:       new(json.RawMessage(`[{"content":"work","status":"pending"}]`)),
					ContextBaseline: &sessionwire.ContextBaseline{Model: "model", PromptTokens: 200, MessageCount: 2},
					EmptyStopStreak: new(2),
				}
			case "candidate CAS":
				step.Messages = []*transcript.Message{{Role: "assistant", Content: "candidate", FinishType: "stop"}}
				step.State.Candidate = &sessionwire.CandidateChange{NextRef: 0}
				result, commitErr := store.Commit(ctx, step)
				require.NoError(t, commitErr)
				step.State.Candidate = &sessionwire.CandidateChange{Expected: result.MessageIDs[0] + 1, NextRef: -1}
				_, commitErr = store.Commit(ctx, step)
				require.ErrorIs(t, commitErr, ErrCompletionCheckConflict)
				step.Messages = nil
				step.State.Candidate.Expected = result.MessageIDs[0]
				step.State.ConfirmedAnswerID = new(result.MessageIDs[0])
				_, commitErr = store.Commit(ctx, step)
				require.NoError(t, commitErr)
				return
			case "outputs and replay":
				step.Outputs = []sessionwire.Output{
					{Type: sessionwire.OutputMessage, Content: "answer", Key: "answer", ReleasesInput: true},
				}
				first, commitErr := store.Commit(ctx, step)
				require.NoError(t, commitErr)
				replay, replayErr := store.Commit(ctx, step)
				require.NoError(t, replayErr)
				assert.Equal(t, first.Outputs[0].OutputID, replay.Outputs[0].OutputID)
				assert.True(t, replay.Outputs[0].Existing)
				return
			case "keyless outputs", "host keyless outputs":
				for range 2 {
					var err error
					if name == "keyless outputs" {
						_, err = store.Commit(
							ctx,
							sessionwire.Commit{
								SessionID: root,
								Outputs: []sessionwire.Output{
									{Type: sessionwire.OutputMessage, Content: "repeatable"},
								},
							},
						)
					} else {
						_, err = store.EnqueueOutput(
							ctx,
							OutputDraft{SessionID: root, Type: sessionwire.OutputMessage, Content: "repeatable"},
						)
					}
					require.NoError(t, err)
				}
				var rows int
				require.NoError(
					t,
					db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_outbox WHERE session_id=? AND source_key IS NULL`, root).
						Scan(&rows),
				)
				assert.Equal(t, 2, rows)
				return
			case "reset context":
				_, writeErr := store.Commit(
					ctx,
					sessionwire.Commit{
						SessionID: root,
						Messages:  []*transcript.Message{{Role: "assistant", Content: "old context"}},
						State: sessionwire.StatePatch{
							ContextBaseline: &sessionwire.ContextBaseline{
								Model:        "model",
								PromptTokens: 100,
								MessageCount: 1,
							},
							EmptyStopStreak: new(4),
						},
					},
				)
				require.NoError(t, writeErr)
				step.State.ResetContext = true
				step.Messages = []*transcript.Message{{Role: "user", Content: "fresh opening"}}
			case "final content":
				step.Messages = []*transcript.Message{
					{
						Role:    "assistant",
						Content: "answer",
						CostUSD: .25,
						Usage:   []byte(`{"promptTokens":10,"completionTokens":4}`),
					},
				}
				step.State.Iteration = new(3)
				step.Outputs = []sessionwire.Output{
					{
						Type:          sessionwire.OutputMessage,
						Content:       "answer",
						MessageRef:    0,
						Phase:         "final",
						ReleasesInput: true,
					},
				}
			case "unfired", "budget suppression", "budget hidden candidate", "budget rejected attempt":
				step.Messages = []*transcript.Message{
					{
						Role:      "assistant",
						Content:   "checkpoint summary",
						CostUSD:   .75,
						ToolCalls: commitToolCalls(t, "danger", "bash"),
					},
				}
				step.ObserveBudget = true
				step.Unfired = sessionwire.Parts{
					Messages: []*transcript.Message{{Role: "user", Content: "continue"}},
					State:    sessionwire.StatePatch{Iteration: new(8)},
					Outputs:  []sessionwire.Output{{Type: sessionwire.OutputMessage, Content: "normal output"}},
				}
				step.State.EmptyStopStreak = new(3)
				if name == "budget hidden candidate" {
					step.Messages[0].ToolCalls = nil
					step.Unfired.State.Candidate = &sessionwire.CandidateChange{NextRef: 0}
				}
				if name == "budget rejected attempt" {
					step.Messages[0].FinishType = "length"
					step.Messages[0].RejectedReason = sessionwire.RejectedReasonOutputLength
					step.Unfired.Messages = []*transcript.Message{
						{Role: "user", Content: sessionwire.OutputLengthRecoveryPrompt},
					}
				}
				if name != "unfired" {
					_, insertErr := db.ExecContext(
						ctx,
						`INSERT INTO session_budgets(root_session_id,state,generation,armed_at,baseline_cost_usd,cost_limit_usd) VALUES(?,'armed',1,?,0,.5)`,
						root,
						step.At,
					)
					require.NoError(t, insertErr)
				}
			case "rollback":
				step.Messages = []*transcript.Message{{Role: "assistant", Content: "must roll back"}}
				step.State.Iteration = new(7)
				step.Outputs = []sessionwire.Output{
					{Type: sessionwire.OutputMessage, Content: "invalid ref", MessageRef: 99, Phase: "final"},
				}
			case "lifecycle fence":
				require.NoError(t, store.UpdateSessionStatus(ctx, root, sessionwire.SessionStatusStopping))
				step.Messages = []*transcript.Message{{Role: "assistant", Content: "late answer"}}
				_, commitErr := store.Commit(ctx, step)
				require.ErrorIs(t, commitErr, ErrSessionStopping)
				step.Mode = sessionwire.CommitLifecycle
			}
			result, commitErr := store.Commit(ctx, step)
			if name == "rollback" {
				require.Error(t, commitErr)
				var rows, iteration int
				require.NoError(
					t,
					db.QueryRowContext(ctx, `SELECT COUNT(*) FROM messages WHERE session_id=?`, root).Scan(&rows),
				)
				require.NoError(
					t,
					db.QueryRowContext(ctx, `SELECT iteration FROM sessions WHERE id=?`, root).Scan(&iteration),
				)
				assert.Zero(t, rows)
				assert.Zero(t, iteration)
				return
			}
			require.NoError(t, commitErr)
			messages, readErr := store.LoadActiveMessages(ctx, root)
			require.NoError(t, readErr)
			switch name {
			case "resolutions":
				assert.Empty(t, messages)
				for _, accepted := range step.Accept {
					assertInputState(t, db, accepted.InputID, accepted.State)
				}
			case "linked acceptance":
				require.Len(t, messages, 2)
				var acceptedID int64
				require.NoError(
					t,
					db.QueryRowContext(ctx, `SELECT accepted_message_id FROM session_inbox WHERE id=?`, step.Accept[0].InputID).
						Scan(&acceptedID),
				)
				assert.Equal(t, messages[1].ID, acceptedID)
			case "messages and retry":
				require.Len(t, messages, 1)
				require.Len(t, result.MessageIDs, 2)
				assert.Equal(t, result.MessageIDs[0]+1, messages[0].ID)
				assert.Equal(t, result.MessageIDs[1], messages[0].ID)
				assert.Equal(t, root, messages[0].SessionID)
				outstanding, recoveryErr := store.HasOutstandingResponseRecovery(ctx, root)
				require.NoError(t, recoveryErr)
				assert.True(t, outstanding)
				_, completion, cost, usageErr := store.GetSessionTreeUsage(ctx, root)
				require.NoError(t, usageErr)
				assert.Equal(t, 4, completion)
				assert.InDelta(t, .25, cost, .000001)
			case "replace":
				require.Len(t, messages, 1)
				assert.Equal(t, "summary", messages[0].Content)
			case "state":
				record, getErr := store.GetSession(ctx, root)
				require.NoError(t, getErr)
				assert.Equal(t, 3, record.Iteration)
				assert.Equal(t, sessionwire.SessionStatusCompleted, record.Status)
				assert.Equal(t, step.State.ContextBaseline, record.ContextBaseline())
				_, getErr = store.Commit(
					ctx,
					sessionwire.Commit{SessionID: root, State: sessionwire.StatePatch{ClearContextBaseline: true}},
				)
				require.NoError(t, getErr)
				record, getErr = store.GetSession(ctx, root)
				require.NoError(t, getErr)
				assert.Nil(t, record.ContextBaseline())
			case "reset context":
				require.Len(t, messages, 1)
				assert.Equal(t, "fresh opening", messages[0].Content)
				record, getErr := store.GetSession(ctx, root)
				require.NoError(t, getErr)
				assert.Nil(t, record.ContextBaseline())
				check, checkErr := store.LoadCompletionCheckState(ctx, root)
				require.NoError(t, checkErr)
				assert.Zero(t, check.EmptyStopStreak)
			case "final content":
				require.Len(t, result.Outputs, 1)
				assert.Equal(t, "answer", result.Outputs[0].Content)
			case "budget suppression", "unfired", "budget hidden candidate", "budget rejected attempt":
				assert.Equal(t, name != "unfired", result.BudgetFired)
				record, getErr := store.GetSession(ctx, root)
				require.NoError(t, getErr)
				check, checkErr := store.LoadCompletionCheckState(ctx, root)
				require.NoError(t, checkErr)
				assert.Equal(t, 3, check.EmptyStopStreak)
				if name == "budget hidden candidate" || name == "budget rejected attempt" {
					require.Len(t, result.Outputs, 1)
					assert.Contains(t, result.Outputs[0].Content, "Budget checkpoint reached")
					assert.NotContains(t, result.Outputs[0].Content, "checkpoint summary")
					var paidRows, toolRows, retryRows int
					var cost float64
					require.NoError(
						t,
						db.QueryRowContext(ctx, `SELECT COUNT(*) FILTER(WHERE cost_usd=.75),COUNT(*) FILTER(WHERE role='tool'),COUNT(*) FILTER(WHERE role='user' AND content=?),SUM(cost_usd) FROM messages WHERE session_id=?`, sessionwire.OutputLengthRecoveryPrompt, root).
							Scan(&paidRows, &toolRows, &retryRows, &cost),
					)
					assert.Equal(t, 1, paidRows)
					assert.Zero(t, toolRows)
					assert.Zero(t, retryRows)
					assert.InDelta(t, .75, cost, .000001)
					assert.Nil(t, check.CandidateID)
					pending, pendingErr := store.CallPending(ctx, root, "danger")
					require.NoError(t, pendingErr)
					assert.False(t, pending)
					return
				}
				if result.BudgetFired {
					assert.Zero(t, record.Iteration)
					require.Len(t, messages, 2)
					assert.Equal(t, budgetToolNotExecuted, messages[1].Content)
					pending, pendingErr := store.CallPending(ctx, root, "danger")
					require.NoError(t, pendingErr)
					assert.False(t, pending)
					require.Len(t, result.Outputs, 1)
					var content string
					require.NoError(
						t,
						db.QueryRowContext(ctx, `SELECT content FROM session_outbox WHERE id=?`, result.Outputs[0].OutputID).
							Scan(&content),
					)
					assert.Contains(t, content, "checkpoint summary\n\nBudget checkpoint reached")
				} else {
					assert.Equal(t, 8, record.Iteration)
					pending, pendingErr := store.CallPending(ctx, root, "danger")
					require.NoError(t, pendingErr)
					assert.True(t, pending)
				}
			}
		})
	}
}

func TestEnqueue_SourcesDedupAndWaking(t *testing.T) {
	for _, source := range []sessionwire.InputSource{sessionwire.InputSourceUser, sessionwire.InputSourceAgent, sessionwire.InputSourceProcess, sessionwire.InputSourceSubagent, sessionwire.InputSourceSchedule, sessionwire.InputSourceCallResult} {
		for _, status := range []sessionwire.SessionStatus{sessionwire.SessionStatusActive, sessionwire.SessionStatusStopping, sessionwire.SessionStatusTerminating, sessionwire.SessionStatusKilled} {
			t.Run(fmt.Sprintf("%s/%s", source, status), func(t *testing.T) {
				store, _, projectID := newTestStore(t)
				rootID := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", map[string]any{})
				root, err := store.GetSession(t.Context(), rootID)
				require.NoError(t, err)
				require.NoError(t, store.UpdateSessionStatus(t.Context(), root.ID, status))
				input := Input{
					SessionID:   root.ID,
					Source:      source,
					Content:     "input",
					DeliveryKey: "delivery",
					Attributes:  map[string]any{"call_id": "call", "tool_id": "sleep"},
				}
				result, enqueueErr := store.Enqueue(t.Context(), input)
				producer := source == sessionwire.InputSourceProcess || source == sessionwire.InputSourceSubagent
				accepts := status == sessionwire.SessionStatusActive ||
					status == sessionwire.SessionStatusStopping && producer
				if !accepts && !producer {
					require.ErrorIs(t, enqueueErr, ErrSessionNotAcceptingInput)
				} else {
					require.NoError(t, enqueueErr)
					assert.Equal(t, accepts, result.Applied)
				}
				if !accepts {
					assert.Empty(t, store.TakeWoken())
					return
				}
				select {
				case <-store.Woken():
				default:
					t.Fatal("committed input did not signal wake")
				}
				assert.Equal(t, []int64{root.ID}, store.TakeWoken())
				duplicate, duplicateErr := store.Enqueue(t.Context(), input)
				require.NoError(t, duplicateErr)
				assert.False(t, duplicate.Applied)
				assert.Empty(t, store.TakeWoken())
				pending, pendingErr := store.ListPending(t.Context(), root.ID)
				require.NoError(t, pendingErr)
				require.Len(t, pending, 1)
				if source == sessionwire.InputSourceUser {
					assert.NotContains(t, pending[0].Attributes, "manager_id")
				}
			})
		}
	}
	for _, name := range []string{"transaction commit", "transaction rollback", "unregistered transaction", "stopped schedule", "call result attributes", "invalid source", "stop preserves producers", "call result recovery"} {
		t.Run(name, func(t *testing.T) {
			store, db, projectID := newTestStore(t)
			root := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)
			input := Input{
				SessionID:   root,
				Source:      sessionwire.InputSourceSchedule,
				Content:     "tick",
				DeliveryKey: "tick",
			}
			switch name {
			case "transaction commit", "transaction rollback":
				err := store.WithTx(t.Context(), func(tx *sql.Tx) error {
					_, enqueueErr := EnqueueTx(t.Context(), tx, input)
					require.NoError(t, enqueueErr)
					assert.Empty(t, store.TakeWoken())
					select {
					case <-store.Woken():
						t.Fatal("wake before commit")
					default:
					}
					if name == "transaction rollback" {
						return fmt.Errorf("producer failed")
					}
					return nil
				})
				if name == "transaction rollback" {
					require.Error(t, err)
					assert.Empty(t, store.TakeWoken())
				} else {
					require.NoError(t, err)
					assert.Equal(t, []int64{root}, store.TakeWoken())
				}
				pending, readErr := store.ListPending(t.Context(), root)
				require.NoError(t, readErr)
				assert.Equal(t, name == "transaction commit", len(pending) == 1)
				return
			case "stop preserves producers":
				for _, source := range []sessionwire.InputSource{sessionwire.InputSourceUser, sessionwire.InputSourceAgent, sessionwire.InputSourceProcess, sessionwire.InputSourceSubagent, sessionwire.InputSourceSchedule, sessionwire.InputSourceCallResult} {
					_, enqueueErr := store.Enqueue(
						t.Context(),
						Input{
							SessionID:  root,
							Source:     source,
							Content:    "input",
							Attributes: map[string]any{"call_id": "sleep", "tool_id": "sleep"},
						},
					)
					require.NoError(t, enqueueErr)
				}
				cancelled, cancelErr := store.CancelPendingInputsForStop(t.Context(), []int64{root}, "stopped")
				require.NoError(t, cancelErr)
				assert.Equal(t, int64(3), cancelled)
				pending, pendingErr := store.ListPending(t.Context(), root)
				require.NoError(t, pendingErr)
				require.Len(t, pending, 3)
				assert.Equal(
					t,
					[]sessionwire.InputSource{
						sessionwire.InputSourceProcess,
						sessionwire.InputSourceSubagent,
						sessionwire.InputSourceSchedule,
					},
					[]sessionwire.InputSource{pending[0].Source, pending[1].Source, pending[2].Source},
				)
				return
			case "call result recovery":
				for _, status := range []sessionwire.SessionStatus{sessionwire.SessionStatusActive, sessionwire.SessionStatusSuspended, sessionwire.SessionStatusError, sessionwire.SessionStatusStopped} {
					recordID := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", nil)
					record, createErr := store.GetSession(t.Context(), recordID)
					require.NoError(t, createErr)
					_, enqueueErr := store.Enqueue(
						t.Context(),
						Input{
							SessionID:  record.ID,
							Source:     sessionwire.InputSourceCallResult,
							Content:    "awake",
							Attributes: map[string]any{"call_id": "sleep", "tool_id": "sleep"},
						},
					)
					require.NoError(t, enqueueErr)
					require.NoError(t, store.UpdateSessionStatus(t.Context(), record.ID, status))
					restarted := NewStore(db)
					runnable, readErr := restarted.ListSessionsWithRecoverableInput(t.Context())
					require.NoError(t, readErr)
					if status == sessionwire.SessionStatusActive || status == sessionwire.SessionStatusSuspended {
						assert.Contains(t, runnable, record.ID)
					} else {
						assert.NotContains(t, runnable, record.ID)
					}
				}
				return
			case "unregistered transaction":
				tx, beginErr := db.BeginTx(t.Context(), nil)
				require.NoError(t, beginErr)
				defer func() { _ = tx.Rollback() }()
				_, err := EnqueueTx(t.Context(), tx, input)
				require.ErrorContains(t, err, "requires WithTx")
				return
			case "stopped schedule":
				require.NoError(t, store.UpdateSessionStatus(t.Context(), root, sessionwire.SessionStatusStopped))
			case "call result attributes":
				input.Source = sessionwire.InputSourceCallResult
			case "invalid source":
				input.Source = "invalid"
			}
			result, enqueueErr := store.Enqueue(t.Context(), input)
			if name == "call result attributes" || name == "invalid source" {
				require.Error(t, enqueueErr)
				assert.Empty(t, store.TakeWoken())
				return
			}
			require.NoError(t, enqueueErr)
			assert.True(t, result.Applied)
			if name == "stopped schedule" {
				record, getErr := store.GetSession(t.Context(), root)
				require.NoError(t, getErr)
				assert.Equal(t, sessionwire.SessionStatusActive, record.Status)
			}
		})
	}
}

func commitToolCalls(t *testing.T, id, name string) json.RawMessage {
	t.Helper()
	encoded, err := json.Marshal([]llmwire.ToolCall{{ID: id, Name: name, Arguments: []byte(`{}`)}})
	require.NoError(t, err)
	return encoded
}
