package sessionstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

// Commit preserves step ordering and fences live-loop writes against lifecycle settlement.
func (s *Store) Commit(ctx context.Context, c sessionwire.Commit) (*sessionwire.CommitResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin session commit: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	c, err = prepareCommitTx(ctx, tx, c)
	if err != nil {
		return nil, err
	}

	result := &sessionwire.CommitResult{}
	if err := applyCommitTx(ctx, tx, c, result); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit session step: %w", err)
	}

	s.recordWoken(c.SessionID)

	if result.BudgetFired && c.RootID != c.SessionID {
		s.recordWoken(c.RootID)
	}

	return result, nil
}

func appendCommitMessages(
	ctx context.Context,
	tx *sql.Tx,
	sessionID int64,
	messages []*transcript.Message,
	result *sessionwire.CommitResult,
) error {
	for _, message := range messages {
		if message == nil {
			return errors.New("nil commit message")
		}

		id, err := insertMessageWith(ctx, tx, sessionID, message)
		if err != nil {
			return err
		}

		result.MessageIDs = append(result.MessageIDs, id)
	}

	return nil
}

func commitOutputsTx(
	ctx context.Context,
	tx *sql.Tx,
	c sessionwire.Commit,
	outputs []sessionwire.Output,
	result *sessionwire.CommitResult,
) error {
	for _, output := range outputs {
		target := output.Session
		if target == 0 {
			target = c.SessionID
		}

		err := requireOutputRoot(ctx, tx, target)
		if errors.Is(err, ErrOutputNotRoot) {
			continue
		}

		if err != nil {
			return err
		}

		key := output.Key
		if key == "" && output.Phase != "" {
			if output.MessageRef < 0 || output.MessageRef >= len(result.MessageIDs) {
				return errors.New("output message reference out of range")
			}

			key = fmt.Sprintf("message:%d:%s", result.MessageIDs[output.MessageRef], output.Phase)
		}

		out, err := insertOutputTx(ctx, tx, OutputDraft{
			SessionID: target, Type: output.Type, Content: output.Content,
			Attributes: output.Attributes, SourceKey: key, ReleasesInput: output.ReleasesInput, CreatedAt: c.At,
		}, c.Mode)
		if err != nil {
			return err
		}

		if out != nil {
			out.LiveContent = output.Content
			out.PersistOnly = output.PersistOnly

			result.Outputs = append(result.Outputs, out)
		}
	}

	return nil
}
