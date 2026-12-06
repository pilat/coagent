package managerdiscovery

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
)

// ListRecentProjects returns the folder-projects that are direct children of
// root, newest activity first. Only direct children: a pick reconstructs the
// folder as root/<name>, so a nested project (or a basename collision) would
// otherwise open the wrong directory. Projects with no sessions sort ahead of all
// others (a just-provisioned project tops the list); every tie breaks by id desc.
// Direct children of temporaryRoot are listed too, flagged, only while they have a live root.
// A live coagent-created worktree root counts for the project registered at its repository.
// Both roots are expected pre-resolved (abs + clean) by the caller.
func listRecentProjects(
	ctx context.Context,
	backend *sessionstore.Store,
	root, temporaryRoot string,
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
		dir := filepath.Dir(r.WorkDir)
		if r.Hidden || (dir != root && (dir != temporaryRoot || !live[r.ID])) {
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
			ID: r.ID, Name: r.Name, Path: r.WorkDir, Temporary: filepath.Dir(r.WorkDir) == temporaryRoot,
		}
		if t, ok := activity[r.ID]; ok {
			p.LastActivity = &t
		}

		projects = append(projects, p)
	}

	sortRecentProjects(projects)

	return projects, nil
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
