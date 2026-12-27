package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/sessionwire"
)

func (s *Service) treeFacts(projectID int64, workDir, repoRoot string) (sessionwire.Tree, error) {
	sandbox, err := s.environments.Sandbox(workDir, repoRoot)
	if err != nil {
		// Run and read failures need exactly "assemble session: <cause>" and "start the session's agent: <cause>".
		// No caller matches the cause.
		return sessionwire.Tree{}, errors.New(err.Error())
	}

	tree := sessionwire.Tree{
		ProjectID: projectID,
		WorkDir:   workDir,
		RepoRoot:  repoRoot,
		Sandbox:   &sandbox,
	}
	if s.config.UnifiedConfig == nil {
		return tree, nil
	}

	cfg := s.config.UnifiedConfig

	tree.WebSearch = cfg.Tools.Search.SearchActive()
	if browser := cfg.Browser; browser != nil {
		tree.Browser = sessionwire.Browser{
			MCPServer: browser.MCPName,
			Model:     browser.Model,
			Effort:    browser.Effort,
			Tools:     slices.Clone(browser.Tools),
		}
	}

	for _, entry := range cfg.Models {
		model := sessionwire.CatalogModel{
			ID:              entry.ID,
			Name:            entry.Name,
			DisplayName:     entry.DisplayName,
			Tags:            slices.Clone(entry.Tags),
			ContextWindow:   entry.ContextWindow,
			InputModalities: slices.Clone(entry.InputModalities),
			EffortLevels:    slices.Clone(entry.EffortLevels),
			NativeSearch:    cfg.SearchNativeActive(entry.ID),
		}
		if entry.Reasoning != nil {
			model.AcceptedEfforts = slices.Clone(entry.Reasoning.Efforts)
		}

		tree.Models = append(tree.Models, model)
	}

	return tree, nil
}

func (s *Service) startTreeAgent(ctx context.Context, root *sessionwire.SessionRecord) (*treeAgent, error) {
	if entry := s.agents.running(root.ID); entry != nil {
		return entry, nil
	}

	workDir, err := s.store.GetProjectWorkDir(ctx, root.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("load work directory for tree %d: %w", root.ID, err)
	}

	repoRoot, _ := root.Attributes["repo_root"].(string)

	tree, err := s.treeFacts(root.ProjectID, workDir, repoRoot)
	if err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("start tree agent: %w", err)
	}

	return s.agents.start(root.ID, tree)
}
