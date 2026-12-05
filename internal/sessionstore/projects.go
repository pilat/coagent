package sessionstore

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// ProjectRow is a project registry row.
type ProjectRow struct {
	ID      int64
	Name    string
	WorkDir string
	Hidden  bool
}

// LiveRoot is one root the session list shows.
type LiveRoot struct {
	ProjectID  int64
	Attributes map[string]any
	UpdatedAt  time.Time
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

// LiveRoots lists every live root, as the session list defines it, with what project listings read from it.
func (s *Store) LiveRoots(ctx context.Context) ([]LiveRoot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.project_id, COALESCE(s.attributes, '{}'), s.updated_at
		FROM sessions s WHERE `+liveChatRootSQL)
	if err != nil {
		return nil, fmt.Errorf("list live roots: %w", err)
	}
	defer rows.Close()

	var roots []LiveRoot

	for rows.Next() {
		var (
			root  LiveRoot
			attrs string
		)

		if err := rows.Scan(&root.ProjectID, &attrs, &root.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan live root: %w", err)
		}

		if err := json.Unmarshal([]byte(attrs), &root.Attributes); err != nil {
			return nil, fmt.Errorf("decode live root attributes: %w", err)
		}

		roots = append(roots, root)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate live roots: %w", err)
	}

	return roots, nil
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
