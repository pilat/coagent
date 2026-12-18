package backgroundprocess

import (
	"context"
	"database/sql"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (s *store) finalizeRunning(
	ctx context.Context,
	tx *sql.Tx,
	id string,
	outcome sessionwire.ProcessState,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, bool, error) {
	recordedExit := end.ExitCode
	if outcome != sessionwire.ProcessStateCompleted && outcome != sessionwire.ProcessStateFailed {
		recordedExit = nil
	}

	now := time.Now().UTC()

	res, err := tx.ExecContext(ctx, `
		UPDATE background_processes
		SET state = ?, exit_code = ?, output_size = ?, finished_at = ?,
			host_intent = CASE WHEN host_intent = '' AND ? <> '' THEN ? ELSE host_intent END
		WHERE id = ? AND state = 'running'`,
		string(outcome), recordedExit, end.OutputSize, now, string(end.HostIntent), string(end.HostIntent),
		id,
	)
	if err != nil {
		return sessionwire.Process{}, false, fmt.Errorf("finalize process: %w", err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return sessionwire.Process{}, false, fmt.Errorf("finalize process: %w", err)
	}

	if rows != 1 {
		return sessionwire.Process{}, false, nil
	}

	winner, err := scanProcess(tx.QueryRowContext(ctx,
		`SELECT `+processColumns+` FROM background_processes WHERE id = ?`, id,
	))
	if err != nil {
		return sessionwire.Process{}, false, fmt.Errorf("finalize process: %w", err)
	}

	if winner.AdvertisedAt != nil && !winner.WakeSuppressed() {
		if _, err := sessionstore.EnqueueTx(ctx, tx, sessionstore.Input{
			SessionID:   winner.SessionID,
			Source:      sessionwire.InputSourceProcess,
			Content:     formatCompletion(winner, end.Preview),
			Attributes:  map[string]any{"process_id": winner.ID},
			DeliveryKey: "process:" + winner.ID,
		}); err != nil {
			return sessionwire.Process{}, false, fmt.Errorf("finalize running: %w", err)
		}
	}

	return winner, true, nil
}

func formatCompletion(process sessionwire.Process, preview sessionwire.OutputPreview) string {
	exitCode := "unavailable"
	if process.ExitCode != nil {
		exitCode = strconv.Itoa(*process.ExitCode)
	}

	status := preview.Status

	duration := process.FinishedAt.Sub(process.CreatedAt).String()

	lines := []string{
		"<process_completion>", "process_id: " + html.EscapeString(process.ID),
		"state: " + html.EscapeString(string(process.State)),
	}
	if reason := process.EndReason(); reason != "" {
		lines = append(lines, "reason: "+html.EscapeString(reason))
	}

	lines = append(lines, "exit_code: "+exitCode,
		"duration: "+duration, "origin_session_id: "+strconv.FormatInt(process.SessionID, 10),
		"output_file: "+html.EscapeString(process.OutputPath), "preview_status: "+status,
	)
	if status == sessionwire.PreviewEmpty {
		lines = append(lines, sessionwire.NothingCaptured)
	}

	if status == sessionwire.PreviewText {
		lines = append(lines, "final_output_preview:", html.EscapeString(preview.Text))
	}

	return strings.Join(append(lines, "</process_completion>"), "\n")
}
