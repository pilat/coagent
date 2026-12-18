package sessionstore

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func enqueueInput(
	ctx context.Context,
	s *Store,
	id int64,
	source sessionwire.InputSource,
	content string,
) (*sessionwire.InboxInput, error) {
	result, err := s.Enqueue(ctx, Input{SessionID: id, Source: source, Content: content})
	if err != nil || result == nil {
		return nil, err
	}
	return result.Input, nil
}

func enqueueFact(ctx context.Context, s *Store,
	id int64,
	source sessionwire.InputSource,
	content string,
	attrs map[string]any,
) (*sessionwire.InboxInput, error) {
	result, err := s.Enqueue(ctx, Input{SessionID: id, Source: source, Content: content, Attributes: attrs})
	if err != nil || result == nil {
		return nil, err
	}
	return result.Input, nil
}

func enqueueUser(ctx context.Context, s *Store, id int64, content string) (*sessionwire.InboxInput, error) {
	return enqueueInput(ctx, s, id, sessionwire.InputSourceUser, content)
}

func appendMessages(ctx context.Context, s *Store, id int64, messages []*transcript.Message) ([]int64, error) {
	result, err := s.Commit(ctx, sessionwire.Commit{SessionID: id, Messages: messages})
	if err != nil {
		return nil, err
	}
	return result.MessageIDs, nil
}

func appendMessage(ctx context.Context, s *Store, id int64, message *transcript.Message) (int64, error) {
	ids, err := appendMessages(ctx, s, id, []*transcript.Message{message})
	if err != nil {
		return 0, err
	}
	return ids[0], nil
}

func acceptInput(ctx context.Context, s *Store, inputID int64, content string) (*transcript.Message, error) {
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

func resolveHandled(ctx context.Context, s *Store, inputID int64, reason string) error {
	in, err := inputFixture(ctx, s, inputID)
	if err != nil {
		return err
	}
	_, err = s.Commit(
		ctx,
		sessionwire.Commit{
			SessionID: in.SessionID,
			Accept: []sessionwire.Accept{
				{InputID: inputID, State: sessionwire.InputStateHandled, Reason: reason, LinkRef: -1},
			},
		},
	)
	return err
}

func stepState(ctx context.Context, s *Store, id int64, iteration int, status sessionwire.SessionStatus) error {
	_, err := s.Commit(
		ctx,
		sessionwire.Commit{SessionID: id, State: sessionwire.StatePatch{Iteration: &iteration, Status: &status}},
	)
	return err
}

func createChild(ctx context.Context, s *Store,
	project, parent, root int64,
	agent, model, reasoning string,
) (int64, error) {
	var id int64
	err := s.WithTx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = CreateSubagentSessionTx(
			ctx,
			tx,
			CreateSubagentSession{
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

func replaceTranscript(ctx context.Context, s *Store,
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

func compactHead(ctx context.Context, s *Store, head []int64) error {
	if len(head) == 0 {
		return nil
	}
	var id int64
	err := sDB(s).QueryRowContext(ctx, "SELECT session_id FROM messages WHERE id = ?", head[0]).Scan(&id)
	if err != nil {
		return err
	}
	_, err = s.Commit(ctx, sessionwire.Commit{SessionID: id, Replace: &sessionwire.Replace{HeadIDs: head}})
	return err
}

func appendPublished(ctx context.Context, s *Store,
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

func answerTool(ctx context.Context, s *Store,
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

func scheduledTurn(ctx context.Context, s *Store,
	id int64,
	key, fingerprint string,
	assistant, result *transcript.Message,
) (int64, int64, bool, error) {
	enqueued, err := s.Enqueue(
		ctx,
		Input{SessionID: id, Source: sessionwire.InputSourceSchedule, Content: result.Content, DeliveryKey: key},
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

func seedCompletionSession(t *testing.T, s *Store, db *sql.DB, project int64) int64 {
	t.Helper()
	record := sessionstoretest.BareRoot(t, s.db, project, "model", "", map[string]any{})
	return record
}

func testStore(db *sql.DB) *Store { return NewStore(db) }
func sDB(s *Store) *sql.DB        { return s.db }
func inputFixture(ctx context.Context, s *Store, id int64) (*sessionwire.InboxInput, error) {
	in := &sessionwire.InboxInput{ID: id}
	err := sDB(
		s,
	).QueryRowContext(ctx, "SELECT session_id,source,raw_content FROM session_inbox WHERE id = ?", id).
		Scan(&in.SessionID, &in.Source, &in.RawContent)
	return in, err
}

func newTestStore(t *testing.T) (*Store, *sql.DB, int64) {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := migrate.OpenDB(context.Background(), dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	provider, err := migrate.NewProvider(db)
	require.NoError(t, err)
	_, err = provider.Up(context.Background())
	require.NoError(t, err)

	res, err := db.ExecContext(
		context.Background(),
		`INSERT INTO projects (work_dir, name) VALUES (?, ?)`,
		t.TempDir(), "test",
	)
	require.NoError(t, err)
	projectID, err := res.LastInsertId()
	require.NoError(t, err)

	return testStore(db), db, projectID
}

func assertInputState(t *testing.T, db *sql.DB, id int64, want sessionwire.InputState) {
	t.Helper()
	var state sessionwire.InputState
	require.NoError(t, db.QueryRowContext(t.Context(), "SELECT state FROM session_inbox WHERE id = ?", id).Scan(&state))
	require.Equal(t, want, state)
}

func internalTurn(ctx context.Context, s *Store,
	id int64,
	key, fingerprint string,
	assistant, result *transcript.Message,
) (int64, int64, bool, error) {
	enqueued, err := s.Enqueue(
		ctx,
		Input{SessionID: id, Source: sessionwire.InputSourceProcess, Content: result.Content, DeliveryKey: key},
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
