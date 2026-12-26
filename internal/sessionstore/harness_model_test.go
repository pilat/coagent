package sessionstore_test

import (
	"context"
	"database/sql"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/migrate"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/transcript"
)

// harnessCommand is deliberately smaller than the implementation API. These
// are the externally meaningful transitions which may be retried, reordered,
// or replayed after a process restart.
type harnessCommand byte

const (
	harnessFinish harnessCommand = iota
	harnessEnqueueFollowUp
	harnessConsumeInput
	harnessStaleCompletion
	harnessRestart
	harnessFinalizeBeforeCrash
	harnessScheduleTick
	harnessFreshSchedule
	harnessScheduleConflict
	harnessCompact
	harnessLaunchProcess
	harnessProcessComplete
	harnessFailStart
)

// harnessRound is one recorded subagent round's phase.
type harnessRound struct {
	ended, delivered bool
}

type harnessModel struct {
	activationSeq    int64
	rounds           []harnessRound
	state            string
	delivered        bool
	pendingInputs    int
	pendingFollowUps int
	liveProcesses    int
	parentResults    []string
	scheduleResults  []string
	tickDelivered    bool
	freshDelivered   bool
}

func newHarnessModel() *harnessModel {
	return &harnessModel{activationSeq: 1, state: "spawned", rounds: []harnessRound{{}}}
}

// rearm opens the next activation and its round.
func (m *harnessModel) rearm() {
	m.activationSeq++
	m.state = "running"
	m.delivered = false
	m.rounds = append(m.rounds, harnessRound{})
}

func (m *harnessModel) current() *harnessRound { return &m.rounds[len(m.rounds)-1] }

func (m *harnessModel) apply(command harnessCommand) {
	switch command {
	case harnessFinish:
		if m.delivered {
			return
		}

		if m.state == "spawned" || m.state == "running" {
			// A live child-owned process makes the stop a yield: one result per activation.
			if m.pendingInputs > 0 || m.liveProcesses > 0 {
				return
			}

			m.state = "completed"
			m.current().ended = true
		}
		if m.state != "completed" && m.state != "error" {
			return
		}

		m.delivered = true
		m.current().delivered = true
		m.parentResults = append(m.parentResults, harnessCompletionText(m.activationSeq))
		if (m.state == "completed" && m.pendingInputs > 0) || (m.state == "error" && m.pendingFollowUps > 0) {
			m.rearm()
		}
	case harnessEnqueueFollowUp:
		m.pendingInputs++
		m.pendingFollowUps++
		if m.delivered && (m.state == "completed" || m.state == "error") {
			m.rearm()
		}
	case harnessConsumeInput:
		m.pendingInputs = 0
		m.pendingFollowUps = 0
	case harnessFailStart:
		if m.state == "spawned" || m.state == "running" {
			m.state = "error"
			m.current().ended = true
			m.pendingInputs -= m.pendingFollowUps
			m.pendingFollowUps = 0
		}
	case harnessFinalizeBeforeCrash:
		if m.pendingInputs == 0 && m.liveProcesses == 0 && (m.state == "spawned" || m.state == "running") {
			m.state = "completed"
			m.current().ended = true
		}
	case harnessLaunchProcess:
		if m.state == "spawned" || m.state == "running" {
			m.liveProcesses++
		}
	case harnessProcessComplete:
		if m.liveProcesses == 0 {
			return
		}

		m.liveProcesses--
		m.pendingInputs++
		if m.delivered && m.state == "completed" {
			m.rearm()
		}
	case harnessScheduleTick:
		if !m.tickDelivered {
			m.tickDelivered = true
			m.scheduleResults = append(m.scheduleResults, "scheduled event")
		}
	case harnessFreshSchedule:
		// The first occurrence replaces the active transcript. Re-delivery of
		// the same identity is a no-op, including after restart.
		if !m.freshDelivered {
			m.freshDelivered = true
			m.parentResults = nil
			m.scheduleResults = nil
		}
	case harnessScheduleConflict:
		// Reusing an identity with a different fingerprint fails closed.
		if !m.tickDelivered {
			m.tickDelivered = true
			m.scheduleResults = append(m.scheduleResults, "scheduled event")
		}
	case harnessCompact:
		// Compaction replaces the whole transcript with one summary row: nothing
		// the parent already saw stays separately observable, and no delivery
		// claim, activation or inbox row moves with it.
		m.parentResults = nil
		m.scheduleResults = nil
	case harnessStaleCompletion, harnessRestart:
		// An old delivery and a process restart cannot change durable protocol state.
	}
}

type harnessProduction struct {
	t      *testing.T
	ctx    context.Context
	db     *sql.DB
	store  *sessionstore.Store
	links  subagent.Store
	parent int64
	child  int64
	callID string
}

func newHarnessProduction(t *testing.T, migratedDB []byte) *harnessProduction {
	t.Helper()

	ctx := context.Background()
	var store *sessionstore.Store
	var db *sql.DB
	var projectID int64
	if migratedDB == nil {
		store, db, projectID = newTestStore(t)
	} else {
		dbPath := filepath.Join(t.TempDir(), "harness.db")
		require.NoError(t, os.WriteFile(dbPath, migratedDB, 0o600))
		var err error
		db, err = migrate.OpenDB(ctx, dbPath)
		require.NoError(t, err)
		t.Cleanup(func() { releaseFixtureDB(db); _ = db.Close() })
		// Fuzzing checks the protocol state machine, not fsync durability. Keep one
		// real SQLite connection but remove disk-flush latency so generated traces
		// explore commands rather than waiting on the temporary filesystem.
		db.SetMaxOpenConns(1)
		_, err = db.ExecContext(ctx, "PRAGMA synchronous=OFF")
		require.NoError(t, err)
		store = testStore(db)
		result, insertErr := db.ExecContext(
			ctx, `INSERT INTO projects (work_dir, name) VALUES (?, ?)`, t.TempDir(), "harness",
		)
		require.NoError(t, insertErr)
		projectID, err = result.LastInsertId()
		require.NoError(t, err)
	}

	parentID := sessionstoretest.BareRoot(t, sDB(store), projectID, "model", "", nil)

	parent, err := store.GetSession(ctx, parentID)
	require.NoError(t, err)
	child, err := createChild(ctx, store, projectID, parent.ID, parent.ID, "general", "model", "")
	require.NoError(t, err)
	seedLink(t, db, parent.ID, child, "model-task")

	return &harnessProduction{
		t: t, ctx: ctx, db: db, store: store, links: subagent.NewStore(db, store),
		parent: parent.ID, child: child, callID: "model-task",
	}
}

func (p *harnessProduction) apply(command harnessCommand) {
	p.t.Helper()

	snapshot := p.snapshot()

	switch command {
	case harnessFinish:
		_, err := appendMessage(
			p.ctx,
			p.store,
			p.child,
			assistantStopMessage(harnessCompletionText(snapshot.activationSeq)),
		)
		require.NoError(p.t, err)
		finalized, err := p.links.Finalize(p.ctx, p.child, false)
		require.NoError(p.t, err)
		if finalized == nil && (snapshot.state != "completed" && snapshot.state != "error") {
			return
		}

		_, _, err = deliverChild(p.ctx, p.store,
			p.parent,
			[]*transcript.Message{{
				Role: llmwire.RoleTool, Content: harnessCompletionText(snapshot.activationSeq),
				ToolCallID: p.callID, ToolName: "subagent_event",
			}},
			p.child,
			snapshot.activationSeq,
		)
		require.NoError(p.t, err)
		rearmed, err := p.links.Rearm(p.ctx, p.child)
		require.NoError(p.t, err)
		wantRearmed := (snapshot.state == "completed" && snapshot.pendingInputs > 0) ||
			(snapshot.state == "error" && snapshot.pendingFollowUps > 0)
		assert.Equal(p.t, wantRearmed, rearmed)
	case harnessEnqueueFollowUp:
		input, err := enqueueInput(p.ctx, p.store, p.child, sessionwire.InputSourceAgent,
			fmt.Sprintf("follow-up %d.%d", snapshot.activationSeq, snapshot.pendingInputs+1),
		)
		require.NoError(p.t, err)
		rearmed, err := p.links.Rearm(p.ctx, p.child)
		require.NoError(p.t, err)
		if snapshot.delivered && (snapshot.state == "completed" || snapshot.state == "error") {
			require.True(p.t, rearmed)
		} else {
			require.False(p.t, rearmed)
		}
		_ = input
	case harnessConsumeInput:
		inputs, err := p.store.ListPending(p.ctx, p.child)
		require.NoError(p.t, err)
		for _, input := range inputs {
			_, err = acceptInput(p.ctx, p.store, input.ID, input.RawContent)
			require.NoError(p.t, err)
		}
	case harnessFailStart:
		link, err := p.links.FailStart(p.ctx, p.child, harnessCompletionText(snapshot.activationSeq))
		require.NoError(p.t, err)
		assert.Equal(p.t, snapshot.state == "spawned" || snapshot.state == "running", link != nil)
	case harnessStaleCompletion:
		if snapshot.activationSeq == 1 {
			return
		}

		_, won, err := deliverChild(p.ctx, p.store,
			p.parent,
			[]*transcript.Message{{
				Role: llmwire.RoleTool, Content: "stale completion",
				ToolCallID: p.callID, ToolName: "subagent_event",
			}},
			p.child,
			snapshot.activationSeq-1,
		)
		require.NoError(p.t, err)
		assert.False(p.t, won, "a stale activation must never cross the rearm boundary")
	case harnessRestart:
		// The store carries no protocol state in memory. Reconstructing it over the
		// same DB represents a daemon restart at this boundary.
		p.store = testStore(p.db)
		p.links = subagent.NewStore(p.db, p.store)
	case harnessFinalizeBeforeCrash:
		_, err := appendMessage(
			p.ctx,
			p.store,
			p.child,
			assistantStopMessage(harnessCompletionText(snapshot.activationSeq)),
		)
		require.NoError(p.t, err)
		finalized, err := p.links.Finalize(p.ctx, p.child, false)
		require.NoError(p.t, err)
		wantFinalized := snapshot.pendingInputs == 0 && snapshot.liveProcesses == 0 &&
			(snapshot.state == "spawned" || snapshot.state == "running")
		assert.Equal(p.t, wantFinalized, finalized != nil)
	case harnessScheduleTick:
		_, _, _, err := scheduledTurn(p.ctx, p.store,
			p.parent,
			"schedule:model:tick",
			"schedule-model-fingerprint",
			&transcript.Message{
				Role:      llmwire.RoleAssistant,
				ToolCalls: []byte(`[{"ID":"schedule-model","Name":"schedule"}]`),
			},
			&transcript.Message{
				Role: llmwire.RoleTool, Content: "scheduled event",
				ToolCallID: "schedule-model", ToolName: "schedule",
			},
		)
		require.NoError(p.t, err)
	case harnessFreshSchedule:
		_, _, err := freshTurn(p.ctx, p.store,
			p.parent,
			"schedule:model:fresh",
			"fresh-model-fingerprint",
			[]*transcript.Message{{Role: llmwire.RoleUser, Content: "fresh scheduled task"}},
		)
		require.NoError(p.t, err)
	case harnessScheduleConflict:
		_, _, _, err := scheduledTurn(p.ctx, p.store,
			p.parent,
			"schedule:model:tick",
			"schedule-model-fingerprint",
			&transcript.Message{
				Role:      llmwire.RoleAssistant,
				ToolCalls: []byte(`[{"ID":"schedule-model","Name":"schedule"}]`),
			},
			&transcript.Message{
				Role: llmwire.RoleTool, Content: "scheduled event",
				ToolCallID: "schedule-model", ToolName: "schedule",
			},
		)
		require.NoError(p.t, err)

		_, _, _, err = scheduledTurn(p.ctx, p.store,
			p.parent,
			"schedule:model:tick",
			"conflicting-fingerprint",
			&transcript.Message{Role: llmwire.RoleAssistant},
			&transcript.Message{Role: llmwire.RoleTool, Content: "wrong"},
		)
		require.NoError(p.t, err)
	case harnessCompact:
		messages, err := p.store.LoadActiveMessages(p.ctx, p.parent)
		require.NoError(p.t, err)

		compacted := make([]int64, 0, len(messages))
		for _, message := range messages {
			compacted = append(compacted, message.ID)
		}

		_, err = replaceTranscript(p.ctx, p.store, p.parent, compacted, []sessionwire.CompactionEntry{
			{Message: &transcript.Message{
				Role: llmwire.RoleUser, Content: "[CONTEXT SUMMARY - previous work condensed]",
			}},
		})
		require.NoError(p.t, err)
	case harnessLaunchProcess:
		if snapshot.state != "spawned" && snapshot.state != "running" {
			return
		}

		p.launchProcess()
	case harnessProcessComplete:
		p.completeProcess(snapshot)
	}
}

func (p *harnessProduction) launchProcess() {
	p.t.Helper()

	var count int
	require.NoError(p.t, p.db.QueryRowContext(p.ctx, `SELECT COUNT(*) FROM background_processes`).Scan(&count))
	now := time.Now().UTC()
	_, err := p.db.ExecContext(p.ctx, `INSERT INTO background_processes
		(id, session_id, root_session_id, tool_call_id, output_path, deadline_at, created_at, advertised_at)
		VALUES (?, ?, ?, 'bash-call', '/tmp/out', ?, ?, ?)`,
		fmt.Sprintf("proc-%d", count), p.child, p.parent, now.Add(time.Hour), now, now)
	require.NoError(p.t, err)
}

// completeProcess mirrors process finalization (terminal row plus inbox row in one
// transaction) followed by the daemon's input-ready re-arm attempt.
func (p *harnessProduction) completeProcess(snapshot harnessSnapshot) {
	p.t.Helper()

	if snapshot.liveProcesses == 0 {
		return
	}

	err := p.store.WithTx(p.ctx, func(tx *sql.Tx) error {
		var id string
		if err := tx.QueryRowContext(p.ctx, `SELECT id FROM background_processes
			WHERE session_id = ? AND state = 'running' ORDER BY id LIMIT 1`, p.child).Scan(&id); err != nil {
			return err
		}

		if _, err := tx.ExecContext(p.ctx, `UPDATE background_processes
			SET state = 'completed', exit_code = 0, finished_at = ? WHERE id = ?`, time.Now().UTC(), id); err != nil {
			return err
		}

		_, err := sessionstore.EnqueueTx(p.ctx, tx, sessionstore.Input{
			SessionID: p.child, Source: sessionwire.InputSourceProcess, Content: "process " + id + " completed",
			DeliveryKey: "process:" + id,
		})

		return err
	})
	require.NoError(p.t, err)

	rearmed, err := p.links.Rearm(p.ctx, p.child)
	require.NoError(p.t, err)
	assert.Equal(p.t, snapshot.delivered && snapshot.state == "completed", rearmed)
}

type harnessSnapshot struct {
	activationSeq    int64
	rounds           []harnessRound
	state            string
	delivered        bool
	pendingInputs    int
	pendingFollowUps int
	liveProcesses    int
	parentResults    []string
	scheduleResults  []string
	tickDelivered    bool
	freshDelivered   bool
}

func (p *harnessProduction) snapshot() harnessSnapshot {
	p.t.Helper()

	var snapshot harnessSnapshot
	var deliveredAt sql.NullInt64
	require.NoError(p.t, p.db.QueryRowContext(p.ctx, `
		SELECT activation_seq, state, delivered_at
		FROM subagent_links WHERE child_id = ?`, p.child,
	).Scan(&snapshot.activationSeq, &snapshot.state, &deliveredAt))
	snapshot.delivered = deliveredAt.Valid
	snapshot.rounds = p.rounds()
	require.NoError(p.t, p.db.QueryRowContext(p.ctx, `
		SELECT COUNT(*) FROM session_inbox
		WHERE session_id = ? AND state = 'pending'`, p.child,
	).Scan(&snapshot.pendingInputs))
	require.NoError(p.t, p.db.QueryRowContext(p.ctx, `
		SELECT COUNT(*) FROM session_inbox
		WHERE session_id = ? AND state = 'pending' AND source IN ('user', 'agent')`, p.child,
	).Scan(&snapshot.pendingFollowUps))
	require.NoError(p.t, p.db.QueryRowContext(p.ctx, `
		SELECT COUNT(*) FROM background_processes
		WHERE session_id = ? AND state = 'running'`, p.child,
	).Scan(&snapshot.liveProcesses))

	messages, err := p.store.LoadActiveMessages(p.ctx, p.parent)
	require.NoError(p.t, err)
	for _, message := range messages {
		if message.Role == llmwire.RoleTool && message.ToolName == "subagent_event" {
			content := message.Content
			if strings.Contains(content, "<subagent_completion>") {
				content = html.UnescapeString(
					strings.TrimSuffix(strings.SplitN(content, "result:\n", 2)[1], "\n</subagent_completion>"),
				)
			}
			firstLine, _, _ := strings.Cut(content, "\n\n")
			snapshot.parentResults = append(snapshot.parentResults, firstLine)
		}
		if message.Role == llmwire.RoleTool && message.ToolName == "schedule" {
			snapshot.scheduleResults = append(snapshot.scheduleResults, message.Content)
		}
	}

	require.NoError(p.t, p.db.QueryRowContext(p.ctx, `
		SELECT EXISTS(
			SELECT 1 FROM session_inbox
			WHERE session_id = ? AND delivery_key = 'schedule:model:tick'
		), EXISTS(
			SELECT 1 FROM session_inbox
			WHERE session_id = ? AND delivery_key = 'schedule:model:fresh'
		)`, p.parent, p.parent,
	).Scan(&snapshot.tickDelivered, &snapshot.freshDelivered))

	return snapshot
}

// rounds reads the child's recorded rounds in order, as phases.
func (p *harnessProduction) rounds() []harnessRound {
	p.t.Helper()

	rows, err := p.db.QueryContext(p.ctx, `SELECT end_state IS NOT NULL, delivered_at IS NOT NULL
		FROM subagent_rounds WHERE child_id = ? ORDER BY seq`, p.child)
	require.NoError(p.t, err)
	defer rows.Close()

	var rounds []harnessRound
	for rows.Next() {
		var round harnessRound
		require.NoError(p.t, rows.Scan(&round.ended, &round.delivered))
		rounds = append(rounds, round)
	}
	require.NoError(p.t, rows.Err())

	return rounds
}

func harnessCompletionText(activationSeq int64) string {
	return fmt.Sprintf("activation %d completed", activationSeq)
}

func assertHarnessMatchesModel(t *testing.T, model *harnessModel, production *harnessProduction) {
	t.Helper()

	actual := production.snapshot()
	assert.Equal(t, model.activationSeq, actual.activationSeq, "activation generation")
	assert.Equal(t, model.rounds, actual.rounds, "recorded rounds")
	assert.Equal(t, model.state, actual.state, "link state")
	assert.Equal(t, model.delivered, actual.delivered, "completion delivery marker")
	assert.Equal(t, model.pendingInputs, actual.pendingInputs, "pending durable inputs")
	assert.Equal(t, model.pendingFollowUps, actual.pendingFollowUps, "pending follow-ups")
	assert.Equal(t, model.liveProcesses, actual.liveProcesses, "live child processes")
	assert.Equal(t, model.parentResults, actual.parentResults, "parent-visible completions")
	assert.Equal(t, model.scheduleResults, actual.scheduleResults, "scheduled deliveries")
	assert.Equal(t, model.tickDelivered, actual.tickDelivered, "tick delivery claim")
	assert.Equal(t, model.freshDelivered, actual.freshDelivered, "fresh delivery claim")
}

func runHarnessCommands(t *testing.T, commands, migratedDB []byte) {
	t.Helper()

	model := newHarnessModel()
	production := newHarnessProduction(t, migratedDB)
	assertHarnessMatchesModel(t, model, production)

	for index, raw := range commands {
		command := harnessCommand(raw % byte(harnessFailStart+1))
		model.apply(command)
		production.apply(command)
		if !assertHarnessMatchesModelAt(t, index, command, model, production) {
			return
		}
	}
}

func assertHarnessMatchesModelAt(
	t *testing.T,
	index int,
	command harnessCommand,
	model *harnessModel,
	production *harnessProduction,
) bool {
	t.Helper()

	actual := production.snapshot()
	step := fmt.Sprintf("step %d command %d", index, command)
	matched := assert.Equal(t, model.activationSeq, actual.activationSeq, step+": activation")
	matched = assert.Equal(t, model.rounds, actual.rounds, step+": rounds") && matched
	matched = assert.Equal(t, model.state, actual.state, step+": state") && matched
	matched = assert.Equal(t, model.delivered, actual.delivered, step+": delivery") && matched
	matched = assert.Equal(t, model.pendingInputs, actual.pendingInputs, step+": inbox") && matched
	matched = assert.Equal(t, model.pendingFollowUps, actual.pendingFollowUps, step+": follow-ups") && matched
	matched = assert.Equal(t, model.liveProcesses, actual.liveProcesses, step+": processes") && matched
	matched = assert.Equal(t, model.parentResults, actual.parentResults, step+": results") && matched
	matched = assert.Equal(t, model.scheduleResults, actual.scheduleResults, step+": schedules") && matched
	matched = assert.Equal(t, model.tickDelivered, actual.tickDelivered, step+": tick claim") && matched
	matched = assert.Equal(t, model.freshDelivered, actual.freshDelivered, step+": fresh claim") && matched

	return matched
}

func TestHarnessModel_AFailedStartEndsItsRoundWithItsQueue(t *testing.T) {
	runHarnessCommands(t, []byte{
		byte(harnessLaunchProcess),
		byte(harnessProcessComplete),
		byte(harnessEnqueueFollowUp),
		byte(harnessFailStart),
		byte(harnessFailStart),
		byte(harnessRestart),
		byte(harnessFinish),
		byte(harnessRestart),
		byte(harnessEnqueueFollowUp),
		byte(harnessStaleCompletion),
		byte(harnessFailStart),
		byte(harnessEnqueueFollowUp),
		byte(harnessFinish),
		byte(harnessConsumeInput),
		byte(harnessFinish),
	}, nil)
}

func TestHarnessModel_DeliveryRearmAndRestart(t *testing.T) {
	runHarnessCommands(t, []byte{
		byte(harnessFinish),
		byte(harnessFinish), // at-least-once duplicate
		byte(harnessRestart),
		byte(harnessEnqueueFollowUp),
		byte(harnessStaleCompletion),
		byte(harnessFinish), // pending follow-up prevents terminalization
		byte(harnessConsumeInput),
		byte(harnessFinalizeBeforeCrash),
		byte(harnessRestart),
		byte(harnessFinish), // recovery delivers the terminal undelivered activation
		byte(harnessFinish), // duplicate in the second activation
		byte(harnessEnqueueFollowUp),
		byte(harnessRestart),
		byte(harnessConsumeInput),
		byte(harnessFinish),
	}, nil)
}

func TestHarnessModel_FollowUpAfterTerminalBeforeDeliveryPreservesBothActivations(t *testing.T) {
	runHarnessCommands(t, []byte{
		byte(harnessFinalizeBeforeCrash),
		byte(harnessEnqueueFollowUp),
		byte(harnessRestart),
		byte(harnessFinish), // deliver activation one, then re-arm behind that barrier
		byte(harnessConsumeInput),
		byte(harnessFinish),
	}, nil)
}

// Every activation has exactly one recorded round, ended and delivered with the link, across
// rearm, a crash between finalization and delivery, restart, stale completions and process wakes.
func TestHarnessModel_RoundsAgreeWithLink(t *testing.T) {
	runHarnessCommands(t, []byte{
		byte(harnessConsumeInput),
		byte(harnessFinalizeBeforeCrash),
		byte(harnessRestart),
		byte(harnessFinish),
		byte(harnessEnqueueFollowUp),
		byte(harnessStaleCompletion),
		byte(harnessConsumeInput),
		byte(harnessLaunchProcess),
		byte(harnessFinish),
		byte(harnessProcessComplete),
		byte(harnessRestart),
		byte(harnessConsumeInput),
		byte(harnessFinish),
		byte(harnessEnqueueFollowUp),
		byte(harnessFinish),
		byte(harnessConsumeInput),
		byte(harnessFinish),
	}, nil)
}

func TestHarnessModel_ChildProcessDefersTheOneResult(t *testing.T) {
	runHarnessCommands(t, []byte{
		byte(harnessLaunchProcess),
		byte(harnessLaunchProcess),
		byte(harnessFinish), // yield: no parent result while the child owns live work
		byte(harnessFinalizeBeforeCrash),
		byte(harnessRestart),
		byte(harnessFinish),
		byte(harnessProcessComplete),
		byte(harnessConsumeInput),
		byte(harnessFinish), // still one live process
		byte(harnessProcessComplete),
		byte(harnessRestart),
		byte(harnessFinish), // the completion input is not consumed yet
		byte(harnessConsumeInput),
		byte(harnessFinish), // the single result of activation one
		byte(harnessFinish),
		byte(harnessProcessComplete), // nothing live: no late rearm
		byte(harnessStaleCompletion),
	}, nil)
}

func TestHarnessModel_ScheduledDeliveryRetryRestartAndFreshReset(t *testing.T) {
	runHarnessCommands(t, []byte{
		byte(harnessScheduleTick),
		byte(harnessScheduleTick), // producer ack failed: exact duplicate
		byte(harnessRestart),
		byte(harnessScheduleTick), // duplicate after process restart
		byte(harnessScheduleConflict),
		byte(harnessFreshSchedule),
		byte(harnessRestart),
		byte(harnessFreshSchedule), // fresh reset is also exactly once
	}, nil)
}

func TestHarnessModel_CompactionInterleavedWithDeliveryAndRestart(t *testing.T) {
	runHarnessCommands(t, []byte{
		byte(harnessScheduleTick),
		byte(harnessFinish),
		byte(harnessCompact), // the summary swallows both, claims stay claimed
		byte(harnessScheduleTick),
		byte(harnessFinish), // at-least-once duplicate after the swap
		byte(harnessEnqueueFollowUp),
		byte(harnessConsumeInput),
		byte(harnessRestart),
		byte(harnessStaleCompletion),
		byte(harnessFinish), // the new activation still reaches the parent
		byte(harnessCompact),
		byte(harnessStaleCompletion),
	}, nil)
}

func TestHarnessModel_PromotedRootRemainsRunnableAcrossRestart(t *testing.T) {
	modelRunnable := false
	production := newHarnessProduction(t, nil)

	requireRootRunnable := func() {
		t.Helper()

		recoverable, err := production.store.ListSessionsWithRecoverableInput(production.ctx)
		require.NoError(t, err)
		assert.Equal(t, modelRunnable, containsSessionID(recoverable, production.parent))
	}

	input, err := enqueueInput(production.ctx, production.store,
		production.parent,
		sessionwire.InputSourceUser,
		"root input before crash",
	)
	require.NoError(t, err)
	_, err = acceptInput(production.ctx, production.store, input.ID, "root input before crash")
	require.NoError(t, err)
	modelRunnable = true
	requireRootRunnable()

	production.store = testStore(production.db)
	requireRootRunnable()

	_, err = appendMessage(production.ctx, production.store, production.parent, &transcript.Message{
		Role: llmwire.RoleAssistant, Content: "answered",
	})
	require.NoError(t, err)
	requireRootRunnable() // restart settles the persisted final without republishing it

	require.NoError(t, production.store.UpdateSessionStatus(
		production.ctx, production.parent, sessionwire.SessionStatusCompleted,
	))
	modelRunnable = false
	requireRootRunnable()

	production.store = testStore(production.db)
	requireRootRunnable()
}

func containsSessionID(ids []int64, target int64) bool {
	return slices.Contains(ids, target)
}

func FuzzHarnessProtocol(f *testing.F) {
	templatePath := filepath.Join(f.TempDir(), "harness-template.db")
	db, err := migrate.OpenDB(f.Context(), templatePath)
	require.NoError(f, err)

	provider, err := migrate.NewProvider(db)
	require.NoError(f, err)
	_, err = provider.Up(f.Context())
	require.NoError(f, err)
	require.NoError(f, db.Close())
	migratedDB, err := os.ReadFile(templatePath)
	require.NoError(f, err)

	f.Add([]byte{0})
	f.Add([]byte{0, 0, 1, 3, 0, 2, 0})
	f.Add([]byte{0, 4, 1, 4, 3, 2, 5, 0, 0})

	f.Fuzz(func(t *testing.T, commands []byte) {
		if len(commands) > 32 {
			commands = commands[:32]
		}

		runHarnessCommands(t, commands, migratedDB)
	})
}
