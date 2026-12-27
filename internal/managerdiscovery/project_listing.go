package managerdiscovery

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/projectpath"
	"github.com/pilat/coagent/internal/sessionstore"
)

type projectRoots struct {
	projects, temporary, worktrees string
}

// listRecentProjects lists visible registered directories except worktrees, newest activity first;
// temporary projects need a live root, with worktree roots counting for their repository.
func listRecentProjects(
	ctx context.Context,
	backend *sessionstore.Store,
	environments environment.Service,
	roots projectRoots,
) ([]controllerapi.RecentProjectInfo, error) {
	rows, err := backend.ListProjects(ctx)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	live, worktreeActivity, err := liveProjects(ctx, backend, rows)
	if err != nil {
		return nil, err
	}

	var (
		filtered []sessionstore.ProjectRow
		ids      []int64
	)

	for _, r := range rows {
		if !roots.includes(r, live[r.ID]) || environments.CheckFolder(ctx, r.WorkDir) != nil {
			continue
		}

		filtered = append(filtered, r)
		ids = append(ids, r.ID)
	}

	activity, err := backend.LatestActivityByProject(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("latest activity: %w", err)
	}

	for id, t := range worktreeActivity {
		if current, ok := activity[id]; !ok || t.After(current) {
			activity[id] = t
		}
	}

	projects := make([]controllerapi.RecentProjectInfo, 0, len(filtered))

	for _, r := range filtered {
		p := controllerapi.RecentProjectInfo{
			ID: r.ID, Name: r.Name, Path: r.WorkDir,
			Temporary:         projectpath.IsTemporaryPath(roots.temporary, r.WorkDir),
			UnderProjectsRoot: filepath.Dir(r.WorkDir) == roots.projects,
		}
		if t, ok := activity[r.ID]; ok {
			p.LastActivity = &t
		}

		projects = append(projects, p)
	}

	sortRecentProjects(projects)

	return projects, nil
}

func (r projectRoots) includes(project sessionstore.ProjectRow, live bool) bool {
	if project.Hidden || projectpath.IsWorktreePath(r.worktrees, project.WorkDir) {
		return false
	}

	if projectpath.IsTemporaryPath(r.temporary, project.WorkDir) && !live {
		return false
	}

	return true
}

// liveProjects reports which projects have a live root, a worktree root counting for its repository's project,
// and the newest activity of the live worktree roots each project's repository holds.
func liveProjects(
	ctx context.Context,
	backend *sessionstore.Store,
	rows []sessionstore.ProjectRow,
) (map[int64]bool, map[int64]time.Time, error) {
	roots, err := backend.LiveRoots(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("live roots: %w", err)
	}

	byDir := make(map[string]int64, len(rows))
	for _, r := range rows {
		byDir[r.WorkDir] = r.ID
	}

	live := make(map[int64]bool, len(roots))
	worktreeActivity := make(map[int64]time.Time)

	for _, root := range roots {
		live[root.ProjectID] = true

		repo := controllerapi.WorktreeRepoRoot(root.Attributes)

		id, ok := byDir[repo]
		if repo == "" || !ok {
			continue
		}

		live[id] = true
		if root.UpdatedAt.After(worktreeActivity[id]) {
			worktreeActivity[id] = root.UpdatedAt
		}
	}

	return live, worktreeActivity, nil
}

// sortRecentProjects orders newest-activity-first; a nil LastActivity (no
// sessions) sorts ahead of any timestamped project, and every tie breaks by id
// descending.
func sortRecentProjects(projects []controllerapi.RecentProjectInfo) {
	sort.SliceStable(projects, func(i, j int) bool {
		a, b := projects[i], projects[j]

		if a.LastActivity == nil || b.LastActivity == nil {
			if (a.LastActivity == nil) != (b.LastActivity == nil) {
				return a.LastActivity == nil
			}

			return a.ID > b.ID
		}

		if a.LastActivity.Equal(*b.LastActivity) {
			return a.ID > b.ID
		}

		return a.LastActivity.After(*b.LastActivity)
	})
}
