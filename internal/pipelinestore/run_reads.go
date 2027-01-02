package pipelinestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

const titleRunes = 80

// runColumns takes name and title from the run's own document: the pipeline may have changed since. The title is
// the first input that has a value, in the order in which the document declares them.
const runColumns = `r.id, r.pipeline_id, json_extract(r.definition, '$.name'), j.work_dir, j.name, r.state, r.started_by,
	r.created_at, r.ended_at, COALESCE(json_extract(r.definition, '$.image'), ''), COALESCE((
		SELECT substr(trim(given.value, char(9, 10, 13, 32)), 1, 1000)
		FROM json_each(r.definition, '$.inputs') declared
		JOIN json_each(r.inputs) given ON given.key = json_extract(declared.value, '$.name')
		WHERE trim(given.value, char(9, 10, 13, 32)) <> '' ORDER BY declared.key LIMIT 1), '')`

const runSelect = `SELECT ` + runColumns + ` FROM runs r
	JOIN pipelines p ON p.id = r.pipeline_id JOIN projects j ON j.id = p.project_id WHERE `

const runPage = `r.id < ?1 AND (?2 = 'null' OR j.work_dir IN (SELECT value FROM json_each(?2)))
	AND (?3 = 0 OR r.pipeline_id = ?3) AND (?4 = '' OR r.state = ?4) ORDER BY r.id DESC LIMIT ?5`

// Runs returns one page of runs, newest first, and whether older ones remain.
func (s *Store) Runs(ctx context.Context, query controllerapi.RunQuery) ([]controllerapi.Run, bool, error) {
	before := query.BeforeID
	if before <= 0 {
		before = math.MaxInt64
	}

	workDirs, err := json.Marshal(query.WorkDirs)
	if err != nil {
		return nil, false, fmt.Errorf("encode project directories: %w", err)
	}

	args := []any{before, string(workDirs), query.PipelineID, query.State, query.Limit + 1}

	statement := runSelect + runPage
	if query.StartKey != "" {
		statement = runSelect + `r.start_key = ?6 AND ` + runPage

		args = append(args, query.StartKey)
	}

	runs, err := s.listRuns(ctx, statement, args...)
	if err != nil {
		return nil, false, err
	}

	more := len(runs) > query.Limit
	if more {
		runs = runs[:query.Limit]
	}

	executions, err := s.runExecutions(ctx, runs, false)
	if err != nil {
		return nil, false, err
	}

	for i := range runs {
		runs[i].Executions = countingNow(executions[runs[i].ID])
	}

	return runs, more, nil
}

// Run returns one run with the pipeline it walks and every execution.
func (s *Store) Run(ctx context.Context, id int64) (controllerapi.RunDetails, error) {
	runs, err := s.listRuns(ctx, runSelect+`r.id = ?1`, id)
	if err != nil {
		return controllerapi.RunDetails{}, err
	}

	if len(runs) == 0 {
		return controllerapi.RunDetails{}, fmt.Errorf("run %d not found", id)
	}

	details := controllerapi.RunDetails{Run: runs[0]}

	details.Pipeline, details.Inputs, err = s.walked(ctx, id)
	if err != nil {
		return controllerapi.RunDetails{}, err
	}

	executions, err := s.runExecutions(ctx, runs, true)
	if err != nil {
		return controllerapi.RunDetails{}, err
	}

	details.Executions = executions[id]
	details.Run.Executions = countingNow(executions[id])

	return details, nil
}

// SessionRuns maps each of the sessions that carries out a block to its run.
func (s *Store) SessionRuns(ctx context.Context, sessionIDs []int64) (map[int64]int64, error) {
	ids, err := json.Marshal(sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("encode session ids: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `SELECT session_id, run_id FROM run_blocks
		WHERE session_id IN (SELECT value FROM json_each(?))`, string(ids))
	if err != nil {
		return nil, fmt.Errorf("list the runs of sessions: %w", err)
	}
	defer rows.Close()

	runs := make(map[int64]int64)

	for rows.Next() {
		var sessionID, runID int64
		if err := rows.Scan(&sessionID, &runID); err != nil {
			return nil, fmt.Errorf("scan the run of a session: %w", err)
		}

		runs[sessionID] = runID
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate the runs of sessions: %w", err)
	}

	return runs, nil
}

// walked returns the pipeline as it was when the run started, and what the run was given.
func (s *Store) walked(ctx context.Context, id int64) (controllerapi.Pipeline, map[string]string, error) {
	var definition controllerapi.Pipeline
	var given map[string]string
	var document, inputs string

	err := s.db.QueryRowContext(ctx, `SELECT definition, inputs FROM runs WHERE id = ?`, id).Scan(&document, &inputs)
	if err != nil {
		return definition, nil, fmt.Errorf("load the pipeline of run %d: %w", id, err)
	}

	if err := json.Unmarshal([]byte(document), &definition); err != nil {
		return definition, nil, fmt.Errorf("decode the pipeline of run %d: %w", id, err)
	}

	if err := json.Unmarshal([]byte(inputs), &given); err != nil {
		return definition, nil, fmt.Errorf("decode the inputs of run %d: %w", id, err)
	}

	return s.describe(definition), given, nil
}

func (s *Store) listRuns(ctx context.Context, query string, args ...any) ([]controllerapi.Run, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer rows.Close()

	var runs []controllerapi.Run

	for rows.Next() {
		var item controllerapi.Run
		var input string

		if err := rows.Scan(&item.ID, &item.PipelineID, &item.PipelineName, &item.WorkDir, &item.ProjectName,
			&item.State, &item.StartedBy, &item.StartedAt, &item.EndedAt, &item.Image, &input); err != nil {
			return nil, fmt.Errorf("scan run: %w", err)
		}

		item.Title = title(input)
		runs = append(runs, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate runs: %w", err)
	}

	return runs, nil
}

// runExecutions returns the executions of the runs, by run and in the order they began; whole adds what has ended
// inside groups, and their items.
func (s *Store) runExecutions(
	ctx context.Context,
	runs []controllerapi.Run,
	whole bool,
) (map[int64][]controllerapi.BlockExecution, error) {
	ids := make([]int64, 0, len(runs))
	for _, item := range runs {
		ids = append(ids, item.ID)
	}

	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, fmt.Errorf("encode run ids: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `SELECT id, run_id, block, COALESCE(session_id, 0), state, exit_status, reason,
			started_at, ended_at, held, dead_end, counted <> 'now', attempt,
			COALESCE(group_id, 0), item, CASE WHEN ?1 THEN COALESCE(items, 'null') ELSE 'null' END
		FROM (SELECT id, run_id, block, session_id, state, exit_status, reason, started_at, ended_at, held, dead_end,
				counted, group_id, item, items,
				SUM(state <> 'skipped') OVER (PARTITION BY run_id, block, group_id, item ORDER BY id) AS attempt
			FROM run_blocks WHERE run_id IN (SELECT value FROM json_each(?2)))
		WHERE ?1 OR group_id IS NULL OR state = 'running' ORDER BY id`,
		whole, string(encoded))
	if err != nil {
		return nil, fmt.Errorf("list the executions of runs: %w", err)
	}
	defer rows.Close()

	executions := make(map[int64][]controllerapi.BlockExecution, len(runs))

	for rows.Next() {
		runID, execution, err := scanBlockExecution(rows)
		if err != nil {
			return nil, err
		}

		executions[runID] = append(executions[runID], execution)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate the executions of runs: %w", err)
	}

	return executions, nil
}

func scanBlockExecution(rows *sql.Rows) (int64, controllerapi.BlockExecution, error) {
	var execution controllerapi.BlockExecution
	var runID int64
	var held, items string

	if err := rows.Scan(&execution.ID, &runID, &execution.Block, &execution.SessionID, &execution.State,
		&execution.ExitStatus, &execution.Reason, &execution.StartedAt, &execution.EndedAt, &held, &execution.DeadEnd,
		&execution.Earlier, &execution.Attempt, &execution.GroupID, &execution.Item, &items); err != nil {
		return 0, controllerapi.BlockExecution{}, fmt.Errorf("scan the execution of a run: %w", err)
	}

	if err := json.Unmarshal([]byte(held), &execution.Held); err != nil {
		return 0, controllerapi.BlockExecution{}, fmt.Errorf("decode what execution %d led to: %w", execution.ID, err)
	}

	var list []json.RawMessage
	if err := json.Unmarshal([]byte(items), &list); err != nil {
		return 0, controllerapi.BlockExecution{}, fmt.Errorf("decode the list of execution %d: %w", execution.ID, err)
	}

	for _, item := range list {
		execution.Items = append(execution.Items, title(pipeline.ItemText(item)))
	}

	return runID, execution, nil
}

func countingNow(executions []controllerapi.BlockExecution) []controllerapi.BlockExecution {
	return slices.DeleteFunc(slices.Clone(executions), func(execution controllerapi.BlockExecution) bool {
		return execution.Earlier || execution.GroupID != 0 && execution.State.Ended()
	})
}

// title is one line; it is only text, so a leading slash means nothing.
func title(input string) string {
	line, _, _ := strings.Cut(input, "\n")

	runes := []rune(strings.TrimSpace(line))
	if len(runes) > titleRunes {
		return string(runes[:titleRunes-1]) + "…"
	}

	return string(runes)
}
