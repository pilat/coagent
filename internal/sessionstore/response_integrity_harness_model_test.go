package sessionstore

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

const (
	integrityLength integrityProtocolCommand = iota
	integrityStop
	integrityRestart
)

type integrityProtocolCommand byte

type integrityProtocolModel struct {
	attempts   int
	rejected   int
	recoveries int
	iteration  int
	usageOut   int
	status     sessionwire.SessionStatus
}

type integrityProtocolProduction struct {
	t      *testing.T
	ctx    context.Context
	db     *sql.DB
	store  *Store
	rootID int64
}

func newIntegrityProtocolModel() *integrityProtocolModel {
	return &integrityProtocolModel{status: sessionwire.SessionStatusActive}
}

func (m *integrityProtocolModel) apply(command integrityProtocolCommand) {
	switch command {
	case integrityLength:
		m.attempts++
		m.rejected++
		m.iteration++
		m.usageOut += 10
		if m.recoveries == 0 {
			m.recoveries = 1
		} else {
			m.status = sessionwire.SessionStatusError
		}
	case integrityStop:
		if m.status == sessionwire.SessionStatusError {
			return
		}
		m.attempts++
		m.iteration++
		m.usageOut += 3
		m.status = sessionwire.SessionStatusCompleted
	case integrityRestart:
	}
}

func newIntegrityProtocolProduction(t *testing.T) *integrityProtocolProduction {
	store, db, projectID := newTestStore(t)
	root := sessionstoretest.BareRoot(t, store.db, projectID, "model", "", map[string]any{})

	return &integrityProtocolProduction{t: t, ctx: t.Context(), db: db, store: store, rootID: root}
}

func (p *integrityProtocolProduction) apply(command integrityProtocolCommand) {
	switch command {
	case integrityLength:
		iteration := p.currentIteration() + 1
		outstanding, err := p.store.HasOutstandingResponseRecovery(p.ctx, p.rootID)
		require.NoError(p.t, err)
		step := sessionwire.Commit{
			SessionID: p.rootID,
			Messages: []*transcript.Message{
				{
					Role:                 "assistant",
					Content:              "partial",
					FinishType:           "length",
					ProviderFinishReason: "length",
					RejectedReason:       sessionwire.RejectedReasonOutputLength,
					Usage:                []byte(`{"promptTokens":5,"completionTokens":10}`),
				},
			},
			State: sessionwire.StatePatch{Iteration: &iteration},
		}
		if outstanding {
			status := sessionwire.SessionStatusError
			step.State.Status = &status
			step.Outputs = []sessionwire.Output{
				{
					Type:          sessionwire.OutputMessage,
					Content:       sessionwire.IntegrityErrorNotice(sessionwire.OutputLengthTerminalError),
					MessageRef:    0,
					Phase:         "final",
					ReleasesInput: true,
				},
			}
		} else {
			step.Unfired.Messages = []*transcript.Message{
				{Role: "user", Content: sessionwire.OutputLengthRecoveryPrompt},
			}
		}
		_, err = p.store.Commit(p.ctx, step)
		require.NoError(p.t, err)
	case integrityStop:
		if p.currentStatus() == sessionwire.SessionStatusError {
			return
		}
		usage := []byte(`{"promptTokens":2,"completionTokens":3}`)
		_, err := appendMessage(p.ctx, p.store, p.rootID, &transcript.Message{
			Role: llmwire.RoleAssistant, Content: "done", FinishType: llmwire.FinishStop, Usage: usage,
		})
		require.NoError(p.t, err)
		require.NoError(
			p.t,
			stepState(p.ctx, p.store, p.rootID, p.currentIteration()+1, sessionwire.SessionStatusCompleted),
		)
	case integrityRestart:
		p.store = testStore(p.db)
	}
}

func (p *integrityProtocolProduction) currentIteration() int {
	var iteration int
	require.NoError(p.t, p.db.QueryRowContext(p.ctx,
		`SELECT iteration FROM sessions WHERE id = ?`, p.rootID).Scan(&iteration))

	return iteration
}

func (p *integrityProtocolProduction) currentStatus() sessionwire.SessionStatus {
	var status sessionwire.SessionStatus
	require.NoError(p.t, p.db.QueryRowContext(p.ctx,
		`SELECT status FROM sessions WHERE id = ?`, p.rootID).Scan(&status))

	return status
}

func (p *integrityProtocolProduction) assertMatches(model *integrityProtocolModel, step int) {
	var attempts, rejected, recoveries, usageOut int
	require.NoError(p.t, p.db.QueryRowContext(p.ctx, `SELECT
		COUNT(*) FILTER (WHERE role = 'assistant' AND finish_type IS NOT NULL),
		COUNT(*) FILTER (WHERE rejected_reason IS NOT NULL),
		COUNT(*) FILTER (WHERE role = 'user' AND content = ?),
		COALESCE(SUM(json_extract(usage, '$.completionTokens')), 0)
		FROM messages WHERE session_id = ?`, sessionwire.OutputLengthRecoveryPrompt, p.rootID).
		Scan(&attempts, &rejected, &recoveries, &usageOut))

	assert.Equal(p.t, model.attempts, attempts, "step %d: attempts", step)
	assert.Equal(p.t, model.rejected, rejected, "step %d: rejected", step)
	assert.Equal(p.t, model.recoveries, recoveries, "step %d: recoveries", step)
	assert.Equal(p.t, model.iteration, p.currentIteration(), "step %d: iteration", step)
	assert.Equal(p.t, model.usageOut, usageOut, "step %d: usage", step)
	assert.Equal(p.t, model.status, p.currentStatus(), "step %d: status", step)

	if recoveries > 0 {
		var rejectedID, recoveryID int64
		require.NoError(p.t, p.db.QueryRowContext(p.ctx, `SELECT id FROM messages
			WHERE session_id = ? AND rejected_reason = 'output_length' ORDER BY id LIMIT 1`, p.rootID).
			Scan(&rejectedID))
		require.NoError(p.t, p.db.QueryRowContext(p.ctx, `SELECT id FROM messages
			WHERE session_id = ? AND role = 'user' AND content = ?`, p.rootID, sessionwire.OutputLengthRecoveryPrompt).
			Scan(&recoveryID))
		assert.Equal(p.t, rejectedID+1, recoveryID, "step %d: retry identity", step)
	}
}

func runIntegrityProtocol(t *testing.T, commands []integrityProtocolCommand) {
	t.Helper()
	model := newIntegrityProtocolModel()
	production := newIntegrityProtocolProduction(t)
	production.assertMatches(model, -1)

	for step, command := range commands {
		model.apply(command)
		production.apply(command)
		production.assertMatches(model, step)
	}
}

func TestHarnessModel_ResponseIntegrityLengthRestartStop(t *testing.T) {
	t.Parallel()

	runIntegrityProtocol(
		t,
		[]integrityProtocolCommand{integrityLength, integrityRestart, integrityStop, integrityRestart},
	)
}

func TestHarnessModel_ResponseIntegrityRepeatedLength(t *testing.T) {
	t.Parallel()

	runIntegrityProtocol(
		t,
		[]integrityProtocolCommand{integrityLength, integrityRestart, integrityLength, integrityRestart},
	)
}
