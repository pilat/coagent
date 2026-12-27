package sessionbuild

import (
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/sessionwire"
)

func testTree(workDir string) sessionwire.Tree {
	return sessionwire.Tree{
		WorkDir: workDir,
		Sandbox: &sessionwire.Sandbox{},
	}
}

func testCatalog(unified *config.UnifiedConfig) []sessionwire.CatalogModel {
	if unified == nil {
		return nil
	}

	models := make([]sessionwire.CatalogModel, 0, len(unified.Models))
	for _, entry := range unified.Models {
		model := sessionwire.CatalogModel{
			ID:              entry.ID,
			Name:            entry.Name,
			DisplayName:     entry.DisplayName,
			Tags:            entry.Tags,
			ContextWindow:   entry.ContextWindow,
			InputModalities: entry.InputModalities,
			EffortLevels:    entry.EffortLevels,
			NativeSearch:    unified.SearchNativeActive(entry.ID),
		}
		if entry.Reasoning != nil {
			model.AcceptedEfforts = entry.Reasoning.Efforts
		}

		models = append(models, model)
	}

	return models
}

func testBrowser(browser *config.BrowserConfig) sessionwire.Browser {
	if browser == nil {
		return sessionwire.Browser{}
	}

	return sessionwire.Browser{
		MCPServer: browser.MCPName,
		Model:     browser.Model,
		Effort:    browser.Effort,
		Tools:     browser.Tools,
	}
}
