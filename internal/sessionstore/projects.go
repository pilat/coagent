package sessionstore

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// ProjectRow is a project registry row.
type ProjectRow struct {
	ID      int64
	Name    string
	WorkDir string
	Hidden  bool
}

func (s *Store) GetOrCreateProject(ctx context.Context, workDir string) (int64, error) {
	absPath, err := filepath.Abs(workDir)
	if err != nil {
		absPath = workDir
	}

	name := filepath.Base(absPath)
	if strings.ContainsRune(name, ':') {
		return 0, fmt.Errorf("project directory name %q is reserved", name)
	}

	return s.getOrCreateProject(ctx, absPath, name)
}

// GetOrCreateNamedProject separates display names from directory identity; ':' stays reserved to
// prevent collisions with directory-derived names.
func (s *Store) GetOrCreateNamedProject(ctx context.Context, workDir, name string) (int64, error) {
	absPath, err := filepath.Abs(workDir)
	if err != nil {
		absPath = workDir
	}

	if name == "" || strings.ContainsRune(name, ':') {
		return 0, fmt.Errorf("invalid project name %q", name)
	}

	return s.getOrCreateProject(ctx, absPath, name)
}

func (s *Store) GetProjectName(ctx context.Context, projectID int64) (string, error) {
	var name string

	err := s.db.QueryRowContext(ctx, `SELECT name FROM projects WHERE id = ?`, projectID).Scan(&name)
	if err != nil {
		return "", fmt.Errorf("project %d not found: %w", projectID, err)
	}

	return name, nil
}

func (s *Store) GetProjectWorkDir(ctx context.Context, projectID int64) (string, error) {
	var workDir string

	err := s.db.QueryRowContext(ctx, `SELECT work_dir FROM projects WHERE id = ?`, projectID).Scan(&workDir)
	if err != nil {
		return "", fmt.Errorf("project %d not found: %w", projectID, err)
	}

	return workDir, nil
}

// ListProjects returns every project. Root-prefix filtering is done by the caller
// in Go, not via SQL LIKE — an underscore in a home path is a LIKE wildcard.
func (s *Store) ListProjects(ctx context.Context) ([]ProjectRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, work_dir, hidden FROM projects`)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()

	var projects []ProjectRow

	for rows.Next() {
		var p ProjectRow
		if err := rows.Scan(&p.ID, &p.Name, &p.WorkDir, &p.Hidden); err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}

		projects = append(projects, p)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate projects: %w", err)
	}

	return projects, nil
}

// ProjectsWithLiveRoot returns which of projectIDs have a live root, as the session list defines it.
func (s *Store) ProjectsWithLiveRoot(ctx context.Context, projectIDs []int64) (map[int64]bool, error) {
	live := make(map[int64]bool, len(projectIDs))
	if len(projectIDs) == 0 {
		return live, nil
	}

	ids, err := json.Marshal(projectIDs)
	if err != nil {
		return nil, fmt.Errorf("encode project ids: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT s.project_id FROM sessions s
		WHERE s.project_id IN (SELECT value FROM json_each(?)) AND `+liveChatRootSQL, string(ids))
	if err != nil {
		return nil, fmt.Errorf("list projects with live roots: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan project with live root: %w", err)
		}

		live[id] = true
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate projects with live roots: %w", err)
	}

	return live, nil
}

func (s *Store) getOrCreateProject(ctx context.Context, absPath, name string) (int64, error) {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO projects (work_dir, name) VALUES (?, ?)`,
		absPath,
		name,
	)
	if err != nil {
		return 0, fmt.Errorf("upsert project: %w", err)
	}

	var projectID int64

	err = s.db.QueryRowContext(ctx, `SELECT id FROM projects WHERE work_dir = ?`, absPath).Scan(&projectID)
	if err != nil {
		return 0, fmt.Errorf("select project: %w", err)
	}

	return projectID, nil
}
