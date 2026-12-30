package daemon

import (
	"slices"

	"github.com/pilat/coagent/internal/sessionwire"
)

type projectAgent struct {
	rootID int64
	entry  *treeAgent
}

func (a *treeAgents) projectStale(projectID int64) bool {
	a.mu.Lock()
	agents := a.projectAgentsLocked(projectID)
	a.mu.Unlock()

	for _, agent := range agents {
		a.mu.Lock()
		process := agent.entry.process
		a.mu.Unlock()

		if process != nil && process.Stale() {
			return true
		}
	}

	return false
}

func (a *treeAgents) neighbours(root *sessionwire.SessionRecord) []projectAgent {
	a.mu.Lock()
	defer a.mu.Unlock()

	previous := a.leaving[root.ID]
	var neighbours []projectAgent

	for _, agent := range a.projectAgentsLocked(root.ProjectID) {
		if agent.rootID != root.ID && agent.entry != previous {
			neighbours = append(neighbours, agent)
		}
	}

	return neighbours
}

func (a *treeAgents) inBox(projectID int64, image string) []projectAgent {
	a.mu.Lock()
	defer a.mu.Unlock()

	return slices.DeleteFunc(a.projectAgentsLocked(projectID), func(agent projectAgent) bool {
		return agent.entry.image != image
	})
}

func (a *treeAgents) projectAgentsLocked(projectID int64) []projectAgent {
	var agents []projectAgent
	seen := make(map[*treeAgent]bool)

	// A live root owns the busy check even when /clear also left an alias.
	for _, entries := range []map[int64]*treeAgent{a.byRoot, a.leaving} {
		for rootID, entry := range entries {
			if entry.projectID == projectID && !seen[entry] {
				agents = append(agents, projectAgent{rootID: rootID, entry: entry})
				seen[entry] = true
			}
		}
	}

	return agents
}
