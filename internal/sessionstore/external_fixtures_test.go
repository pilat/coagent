package sessionstore_test

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/transcript"
)

var fixtureDBs sync.Map

func enqueueInput(ctx context.Context, s *sessionstore.Store,
	id int64,
	source sessionwire.InputSource,
	content string,
) (*sessionwire.InboxInput, error) {
	result, err := s.Enqueue(ctx, sessionstore.Input{SessionID: id, Source: source, Content: content})
	if err != nil || result == nil {
		return nil, err
	}
	return result.Input, nil
}

func appendMessages(ctx context.Context, s *sessionstore.Store,
	id int64,
	messages []*transcript.Message,
) ([]int64, error) {
	result, err := s.Commit(ctx, sessionwire.Commit{SessionID: id, Messages: messages})
	if err != nil {
		return nil, err
	}
	return result.MessageIDs, nil
}

func appendMessage(ctx context.Context, s *sessionstore.Store, id int64, message *transcript.Message) (int64, error) {
	ids, err := appendMessages(ctx, s, id, []*transcript.Message{message})
	if err != nil {
		return 0, err
	}
	return ids[0], nil
}

func acceptInput(ctx context.Context, s *sessionstore.Store,
	inputID int64,
	content string,
) (*transcript.Message, error) {
	in, err := inputFixture(ctx, s, inputID)
	if err != nil {
		return nil, err
	}
	result, err := s.Commit(
		ctx,
		sessionwire.Commit{
			SessionID: in.SessionID,
			Accept: []sessionwire.Accept{
				{
					InputID:    inputID,
					State:      sessionwire.InputStateAccepted,
					Content:    content,
					LinkRef:    -1,
					ModelBound: true,
				},
			},
		},
	)
	if err != nil {
		return nil, err
	}
	messages, err := s.LoadActiveMessages(ctx, in.SessionID)
	if err != nil {
		return nil, err
	}
	for _, msg := range messages {
		if msg.ID == result.MessageIDs[0] {
			return msg, nil
		}
	}
	return nil, fmt.Errorf("accepted message missing")
}

func stepState(ctx context.Context, s *sessionstore.Store,
	id int64,
	iteration int,
	status sessionwire.SessionStatus,
) error {
	_, err := s.Commit(
		ctx,
		sessionwire.Commit{SessionID: id, State: sessionwire.StatePatch{Iteration: &iteration, Status: &status}},
	)
	return err
}

func createChild(ctx context.Context, s *sessionstore.Store,
	project, parent, root int64,
	agent, model, reasoning string,
) (int64, error) {
	var id int64
	err := s.WithTx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = sessionstore.CreateSubagentSessionTx(
			ctx,
			tx,
			sessionstore.CreateSubagentSession{
				ProjectID:      project,
				ParentID:       parent,
				RootID:         root,
				AgentType:      agent,
				Model:          model,
				ReasoningLevel: reasoning,
			},
		)
		return err
	})
	return id, err
}

func replaceTranscript(ctx context.Context, s *sessionstore.Store,
	id int64,
	head []int64,
	entries []sessionwire.CompactionEntry,
) ([]int64, error) {
	_, err := s.Commit(
		ctx,
		sessionwire.Commit{SessionID: id, Replace: &sessionwire.Replace{HeadIDs: head, Entries: entries}},
	)
	if err != nil {
		return nil, err
	}
	messages, err := s.LoadActiveMessages(ctx, id)
	var ids []int64
	for _, m := range messages {
		ids = append(ids, m.ID)
	}
	return ids, err
}

func appendPublished(ctx context.Context, s *sessionstore.Store,
	id int64,
	message *transcript.Message,
	kind sessionwire.OutputType,
	content string,
	releases bool,
) (int64, *sessionwire.OutputCommit, error) {
	result, err := s.Commit(
		ctx,
		sessionwire.Commit{
			SessionID: id,
			Messages:  []*transcript.Message{message},
			Outputs: []sessionwire.Output{
				{Type: kind, Content: content, ReleasesInput: releases, MessageRef: 0, Phase: "reply"},
			},
		},
	)
	if err != nil {
		return 0, nil, err
	}
	var output *sessionwire.OutputCommit
	if len(result.Outputs) > 0 {
		output = result.Outputs[0]
	}
	return result.MessageIDs[0], output, nil
}

func answerTool(ctx context.Context, s *sessionstore.Store,
	id int64,
	message *transcript.Message,
	outputs []string,
) (int64, []*sessionwire.OutputCommit, error) {
	var parts []sessionwire.Output
	for i, draft := range outputs {
		parts = append(
			parts,
			sessionwire.Output{
				Type:          sessionwire.OutputMessage,
				Content:       draft,
				Key:           fmt.Sprintf("tool:%s:direct:%d", message.ToolCallID, i),
				ReleasesInput: true,
			},
		)
	}
	result, err := s.Commit(
		ctx,
		sessionwire.Commit{SessionID: id, ToolResults: []*transcript.Message{message}, Outputs: parts},
	)
	if err != nil {
		return 0, nil, err
	}
	return result.MessageIDs[0], result.Outputs, nil
}

func scheduledTurn(ctx context.Context, s *sessionstore.Store,
	id int64,
	key, fingerprint string,
	assistant, result *transcript.Message,
) (int64, int64, bool, error) {
	enqueued, err := s.Enqueue(
		ctx,
		sessionstore.Input{
			SessionID:   id,
			Source:      sessionwire.InputSourceSchedule,
			Content:     result.Content,
			DeliveryKey: key,
		},
	)
	if err != nil {
		return 0, 0, false, err
	}
	if !enqueued.Applied {
		return 0, 0, false, nil
	}
	committed, err := s.Commit(
		ctx,
		sessionwire.Commit{
			SessionID: id,
			Messages:  []*transcript.Message{assistant, result},
			Outputs: []sessionwire.Output{
				{
					Type:       sessionwire.OutputMessage,
					Content:    result.Content,
					Key:        "schedule:" + key + ":announcement",
					Attributes: map[string]any{"source": "scheduler"},
				},
			},
			Accept: []sessionwire.Accept{
				{InputID: enqueued.Input.ID, State: sessionwire.InputStateAccepted, LinkRef: 1, ModelBound: true},
			},
		},
	)
	if err != nil {
		return 0, 0, false, err
	}
	return committed.MessageIDs[0], committed.MessageIDs[1], true, nil
}

func freshTurn(ctx context.Context, s *sessionstore.Store,
	id int64,
	key, fingerprint string,
	messages []*transcript.Message,
) ([]int64, bool, error) {
	enqueued, err := s.Enqueue(
		ctx,
		sessionstore.Input{
			SessionID:   id,
			Source:      sessionwire.InputSourceSchedule,
			Content:     "fresh scheduled task",
			DeliveryKey: key,
			Attributes:  map[string]any{"fresh": true},
		},
	)
	if err != nil {
		return nil, false, err
	}
	if !enqueued.Applied {
		return nil, false, nil
	}
	committed, err := s.Commit(
		ctx,
		sessionwire.Commit{
			SessionID: id,
			Messages:  messages,
			Accept: []sessionwire.Accept{
				{InputID: enqueued.Input.ID, State: sessionwire.InputStateAccepted, LinkRef: 0, ModelBound: true},
			},
			State: sessionwire.StatePatch{ResetContext: true},
		},
	)
	if err != nil {
		return nil, false, err
	}
	return committed.MessageIDs, true, nil
}

func seedCompletionSession(t *testing.T, s *sessionstore.Store, db *sql.DB, project int64) int64 {
	t.Helper()
	record := sessionstoretest.BareRoot(t, sDB(s), project, "model", "", map[string]any{})
	return record
}

func assistantStopMessage(content string) *transcript.Message {
	return &transcript.Message{Role: "assistant", Content: content, FinishType: "stop"}
}

func testStore(db *sql.DB) *sessionstore.Store {
	s := sessionstore.NewStore(db)
	fixtureDBs.Store(s, db)
	return s
}
func sDB(s *sessionstore.Store) *sql.DB { db, _ := fixtureDBs.Load(s); return db.(*sql.DB) }
func inputFixture(ctx context.Context, s *sessionstore.Store, id int64) (*sessionwire.InboxInput, error) {
	in := &sessionwire.InboxInput{ID: id}
	err := sDB(
		s,
	).QueryRowContext(ctx, "SELECT session_id,source,raw_content FROM session_inbox WHERE id = ?", id).
		Scan(&in.SessionID, &in.Source, &in.RawContent)
	return in, err
}

func deliverChild(ctx context.Context, s *sessionstore.Store,
	parent int64,
	messages []*transcript.Message,
	child, seq int64,
) ([]int64, bool, error) {
	link, err := subagent.NewStore(sDB(s), s).GetLink(ctx, child)
	if err != nil {
		return nil, false, err
	}
	producer := subagent.NewStore(sDB(s), s)
	if !link.Terminal() && seq == link.ActivationSeq {
		_, err = appendMessage(ctx, s, child, assistantStopMessage(messages[len(messages)-1].Content))
		if err != nil {
			return nil, false, err
		}
		_, err = producer.Finalize(ctx, child, false)
		if err != nil {
			return nil, false, err
		}
		link, err = subagent.NewStore(sDB(s), s).GetLink(ctx, child)
		if err != nil {
			return nil, false, err
		}
	}
	link.ParentID = parent
	link.ActivationSeq = seq
	won, err := producer.DeliverBackgroundCompletion(ctx, *link, 0)
	if err != nil || !won {
		return nil, won, err
	}
	input, err := s.PeekPending(ctx, parent)
	if err != nil {
		return nil, false, err
	}
	prepared := make([]*transcript.Message, len(messages))
	for i, msg := range messages {
		stored := *msg
		prepared[i] = &stored
	}
	prepared[len(prepared)-1].Content = input.RawContent
	committed, err := s.Commit(
		ctx,
		sessionwire.Commit{
			SessionID: parent,
			Messages:  prepared,
			Accept: []sessionwire.Accept{
				{
					InputID:    input.ID,
					State:      sessionwire.InputStateAccepted,
					LinkRef:    len(prepared) - 1,
					ModelBound: true,
				},
			},
		},
	)
	if err != nil {
		return nil, false, err
	}
	return committed.MessageIDs, true, nil
}

func releaseFixtureDB(db *sql.DB) {
	fixtureDBs.Range(func(key, value any) bool {
		if value == db {
			fixtureDBs.Delete(key)
		}
		return true
	})
}
