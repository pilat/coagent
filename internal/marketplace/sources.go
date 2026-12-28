package marketplace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

// sourceDir tracks where a skill or subagent was loaded from.
// Used to apply plugin prefixes to marketplace items.
type sourceDir struct {
	path       string
	pluginName string
	root       string
}

// Sources returns files in configuration order so later entries keep their precedence.
func (c *Service) Sources(ctx context.Context) ([]sessionwire.SourceFile, []sessionwire.SourceFile) {
	log := logger.Ctx(ctx).Named("marketplace.sources")

	var sources sessionwire.Sources

	for _, entry := range c.marketplaces {
		skillDirs, agentDirs, err := c.resolve(ctx, entry)
		if err != nil {
			log.Warn("processing_marketplace_failed", zap.String("url", entry.URL), zap.Error(err))

			continue
		}

		for _, dir := range skillDirs {
			sources.Skills = append(sources.Skills, dir.read(ctx, sessionwire.ReadSkillFiles)...)
			limitSources(ctx, &sources)
		}

		for _, dir := range agentDirs {
			sources.Subagents = append(sources.Subagents, dir.read(ctx, sessionwire.ReadSubagentFiles)...)
			limitSources(ctx, &sources)
		}
	}

	return sources.Skills, sources.Subagents
}

func limitSources(ctx context.Context, sources *sessionwire.Sources) {
	for _, path := range sessionwire.LimitSources(sources) {
		logger.Ctx(ctx).Named("marketplace.sources").Warn("source_limit", zap.String("path", path))
	}
}

func (d sourceDir) read(ctx context.Context, reader sessionwire.SourceReader) []sessionwire.SourceFile {
	log := logger.Ctx(ctx).Named("marketplace.sources")

	files, err := d.readFiles(reader)
	if err != nil {
		log.Warn("marketplace_sources_unreadable",
			zap.String("plugin", d.pluginName),
			zap.Error(err))
	}

	return files
}

func (d sourceDir) readFiles(reader sessionwire.SourceReader) ([]sessionwire.SourceFile, error) {
	root, err := os.OpenRoot(d.root)
	if err != nil {
		return nil, fmt.Errorf("open marketplace source root: %w", err)
	}
	defer func() { _ = root.Close() }()

	relative, err := filepath.Rel(d.root, d.path)
	if err != nil {
		return nil, fmt.Errorf("name marketplace source directory: %w", err)
	}

	files, readErr := reader(root.FS(), filepath.ToSlash(relative))
	files, folderErr := sessionwire.ReadSkillFolders(files, root.OpenRoot)

	for index := range files {
		files[index].Plugin = d.pluginName
		files[index].Path = filepath.Join(d.root, filepath.FromSlash(files[index].Path))
	}

	if err := errors.Join(readErr, folderErr); err != nil {
		return files, fmt.Errorf("read marketplace sources: %w", err)
	}

	return files, nil
}
