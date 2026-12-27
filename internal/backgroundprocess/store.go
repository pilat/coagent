package backgroundprocess

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

const processColumns = `id, session_id, root_session_id, tool_call_id, output_path,
	deadline_at, created_at, advertised_at, output_size, exit_code, host_intent,
	state, finished_at`

var _ Store = (*store)(nil)

type store struct {
	db       *sql.DB
	sessions *sessionstore.Store
}

// Store owns ordinary durable background-process ledger access.
type Store interface {
	InsertProcess(ctx context.Context, process sessionwire.Process) error
	GetProcess(ctx context.Context, id string) (sessionwire.Process, error)
	ListRunning(ctx context.Context) ([]sessionwire.Process, error)
	ListAdvertisedBySessions(
		ctx context.Context,
		sessionIDs []int64,
		before string,
		limit int,
	) ([]sessionwire.Process, bool, error)
	ListRunningByRoot(ctx context.Context, rootSessionID int64) ([]sessionwire.Process, error)
	ListRunningBySessions(ctx context.Context, sessionIDs []int64) ([]sessionwire.Process, error)
	RecordIntent(ctx context.Context, id string, intent sessionwire.ProcessIntent) (bool, error)
	Advertise(ctx context.Context, id string, at time.Time) (bool, error)
	Finalize(ctx context.Context, id string, end sessionwire.ProcessEnd) (sessionwire.Process, bool, error)
	UpdateOutputSize(ctx context.Context, id string, size int64) error
	CountTerminalByIntentSince(
		ctx context.Context,
		rootSessionID int64,
		intent sessionwire.ProcessIntent,
		since time.Time,
	) (int, error)
}

// NewStore returns the SQL-backed process ledger.
func NewStore(db *sql.DB, sessions *sessionstore.Store) Store {
	return &store{db: db, sessions: sessions}
}

func (s *store) InsertProcess(ctx context.Context, process sessionwire.Process) error {
	var advertisedAt any
	if process.AdvertisedAt != nil {
		advertisedAt = *process.AdvertisedAt
	}

	result, err := s.db.ExecContext(ctx, `
		INSERT INTO background_processes (
			id, session_id, root_session_id, tool_call_id, output_path,
			deadline_at, created_at, advertised_at, output_size, host_intent, state
		) SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ? FROM sessions
		WHERE id = ? AND killed_at IS NULL AND status NOT IN ('stopping', 'stopped', 'terminating', 'killed')`,
		process.ID,
		process.SessionID,
		process.RootSessionID,
		process.ToolCallID,
		process.OutputPath,
		process.Deadline,
		process.CreatedAt,
		advertisedAt,
		process.OutputSize,
		string(process.HostIntent),
		string(process.State),
		process.RootSessionID,
	)
	if err != nil {
		return fmt.Errorf("insert background process: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count inserted process rows: %w", err)
	}

	if rows == 0 {
		return errors.New("session tree is being stopped")
	}

	return nil
}

func (s *store) GetProcess(ctx context.Context, id string) (sessionwire.Process, error) {
	row := s.db.QueryRowContext(
		ctx, `SELECT `+processColumns+` FROM background_processes WHERE id = ?`, id,
	)

	process, err := scanProcess(row)
	if errors.Is(err, sql.ErrNoRows) {
		return sessionwire.Process{}, fmt.Errorf("get process %s: %w", id, sessionwire.ErrProcessNotFound)
	}

	return process, err
}

func (s *store) ListRunning(ctx context.Context) ([]sessionwire.Process, error) {
	return s.list(ctx,
		`SELECT `+processColumns+` FROM background_processes WHERE state = 'running'`,
	)
}

func (s *store) ListRunningByRoot(ctx context.Context, rootSessionID int64) ([]sessionwire.Process, error) {
	return s.list(ctx,
		`SELECT `+processColumns+` FROM background_processes
		 WHERE root_session_id = ? AND state = 'running'`, rootSessionID,
	)
}

func (s *store) ListRunningBySessions(ctx context.Context, sessionIDs []int64) ([]sessionwire.Process, error) {
	encoded, err := json.Marshal(sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("encode process owner sessions: %w", err)
	}

	return s.list(ctx,
		`SELECT `+processColumns+` FROM background_processes
		 WHERE session_id IN (SELECT value FROM json_each(?)) AND state = 'running'`, encoded,
	)
}

// RecordIntent durably records the first terminal cause. It fails only when
// the process already left the running state; an existing intent is kept.
func (s *store) RecordIntent(ctx context.Context, id string, intent sessionwire.ProcessIntent) (bool, error) {
	if intent == sessionwire.ProcessIntentNone {
		return false, errors.New("record intent: empty intent")
	}

	res, err := s.db.ExecContext(ctx, `
		UPDATE background_processes SET host_intent = ?
		WHERE id = ? AND state = 'running' AND host_intent = ''`,
		string(intent), id,
	)
	if err != nil {
		return false, fmt.Errorf("record process intent: %w", err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("record process intent: %w", err)
	}

	return rows == 1, nil
}

// Advertise promotes a still-running unadvertised candidate at the
// foreground-grace boundary. won=false means the process already
// terminalized; the foreground result then wins over background promotion.
func (s *store) Advertise(ctx context.Context, id string, at time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE background_processes SET advertised_at = ?
		WHERE id = ? AND advertised_at IS NULL AND state = 'running'`,
		at, id,
	)
	if err != nil {
		return false, fmt.Errorf("advertise process: %w", err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("advertise process: %w", err)
	}

	return rows == 1, nil
}

// Finalize preserves the first cause and commits its completion with the terminal row.
// Repeated or losing finalization returns the stored winner with won=false.
func (s *store) Finalize(
	ctx context.Context,
	id string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, bool, error) {
	var winner sessionwire.Process
	var won bool

	err := s.sessions.WithTx(ctx, func(tx *sql.Tx) error {
		var intent string

		var state string
		if err := tx.QueryRowContext(ctx, "SELECT host_intent, state FROM background_processes WHERE id = ?", id).
			Scan(&intent, &state); err != nil {
			return fmt.Errorf("finalize process: %w", err)
		}

		if state != string(sessionwire.ProcessStateRunning) {
			var err error
			winner, err = scanProcess(
				tx.QueryRowContext(ctx, "SELECT "+processColumns+" FROM background_processes WHERE id = ?", id),
			)

			return err
		}

		outcome := end.State

		switch {
		case sessionwire.ProcessIntent(intent) != sessionwire.ProcessIntentNone:
			outcome = sessionwire.IntentToState(sessionwire.ProcessIntent(intent))
		case end.HostIntent != sessionwire.ProcessIntentNone:
			outcome = sessionwire.IntentToState(end.HostIntent)
		}
		var err error
		winner, won, err = s.finalizeRunning(ctx, tx, id, outcome, end)

		return err
	})
	if err != nil {
		return winner, won, fmt.Errorf("finalize: %w", err)
	}

	return winner, won, nil
}

func (s *store) UpdateOutputSize(ctx context.Context, id string, size int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE background_processes SET output_size = ? WHERE id = ?`, size, id,
	)
	if err != nil {
		return fmt.Errorf("update process output size: %w", err)
	}

	return nil
}

func (s *store) CountTerminalByIntentSince(
	ctx context.Context,
	rootSessionID int64,
	intent sessionwire.ProcessIntent,
	since time.Time,
) (int, error) {
	var count int

	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM background_processes
		WHERE root_session_id = ? AND host_intent = ? AND state <> 'running' AND finished_at >= ?`,
		rootSessionID, string(intent), since).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count terminal processes by intent: %w", err)
	}

	return count, nil
}
