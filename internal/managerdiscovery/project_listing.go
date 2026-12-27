package managerdiscovery

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/projectpath"
	"github.com/pilat/coagent/internal/sessionstore"
)

type projectRoots struct {
	projects, temporary string
}

// listRecentProjects lists visible registered directories, newest activity first;
// temporary projects need a live root.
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

	live, err := backend.LiveProjects(ctx)
	if err != nil {
		return nil, fmt.Errorf("live projects: %w", err)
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
	if project.Hidden {
		return false
	}

	if projectpath.IsTemporaryPath(r.temporary, project.WorkDir) && !live {
		return false
	}

	return true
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
