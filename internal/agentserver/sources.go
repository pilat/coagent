package agentserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"go.uber.org/zap"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Marketplaces supplies the clone-confined files in configuration order.
type Marketplaces interface {
	Sources(ctx context.Context) (skills []sessionwire.SourceFile, subagents []sessionwire.SourceFile)
}

// ExpandReferences replaces ${NAME} in text by the value of that name and fails on an unknown one.
type ExpandReferences func(values map[string]string, text string) (string, error)

// loggedFS names each file that cannot be opened, because a SourceReader leaves such a file out in silence.
type loggedFS struct {
	files fs.FS
	log   func(err error)
}

// Sources gathers server-owned inputs without choosing a path from an agent request.
type Sources struct {
	marketplaces Marketplaces
	mcpServers   MCPServers
	expand       ExpandReferences
}

// NewSources keeps the expansion of references on the server beside the registry.
func NewSources(marketplaces Marketplaces, mcpServers MCPServers, expand ExpandReferences) *Sources {
	return &Sources{
		marketplaces: marketplaces,
		mcpServers:   mcpServers,
		expand:       expand,
	}
}

// Open records refused inputs before a reader can discard them.
func (l loggedFS) Open(name string) (fs.File, error) {
	file, err := l.files.Open(name)
	if err != nil {
		err = fmt.Errorf("open global source %s: %w", name, err)
		l.log(err)

		return nil, err
	}

	return file, nil
}

// LoadSources derives every source scope from the authenticated session's record.
func (s *Server) LoadSources(
	ctx context.Context,
	request *agentv1.LoadSourcesRequest,
) (*agentv1.LoadSourcesResponse, error) {
	record, _, err := s.callerRecord(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, callError(err)
	}

	commands, _ := ctx.Value(controlKey{}).(*control)

	data, err := encode(s.sources.load(ctx, record.ProjectID, commands.virtualKeys), nil)
	if err != nil {
		return nil, err
	}

	return &agentv1.LoadSourcesResponse{Sources: data}, nil
}

func (s *Sources) load(ctx context.Context, projectID int64, virtualKeys map[string]string) sessionwire.Sources {
	var sources sessionwire.Sources

	skills, subagents := s.marketplaces.Sources(ctx)
	sources.Skills = skills
	sources.Subagents = subagents

	path, content, err := coagenthome.ReadGlobalContext()
	logSourceRead(ctx, "global_context_unreadable", err)

	sources.Context = sourceFile(path, content)

	sources.Skills = append(sources.Skills, globalSources(ctx, coagenthome.GlobalSkills, sessionwire.ReadSkillFiles)...)
	trimSources(ctx, &sources)
	sources.Subagents = append(
		sources.Subagents,
		globalSources(ctx, coagenthome.GlobalSubagents, sessionwire.ReadSubagentFiles)...)

	settingsPath, settingsContent, settingsErr := coagenthome.ReadSettings()
	logSourceRead(ctx, "hook_settings_unreadable", settingsErr)

	if settingsErr == nil {
		sources.HookSettings = sourceFile(settingsPath, settingsContent)
	}

	trimSources(ctx, &sources)

	sources.MCPServers = s.launchable(ctx, projectID, virtualKeys)

	return sources
}

// One unusable server must not prevent the remaining session tools from starting.
func (s *Sources) launchable(
	ctx context.Context,
	projectID int64,
	virtualKeys map[string]string,
) []sessionwire.MCPServer {
	log := logger.Ctx(ctx).Named("session.mcp")

	defs, err := s.mcpServers.ListForProject(ctx, projectID)
	if err != nil {
		log.Warn("mcp_registry_read_failed", zap.Int64("project", projectID), zap.Error(err))

		return nil
	}

	var servers []sessionwire.MCPServer

	for _, def := range defs {
		env, err := s.expandEnv(def.Env, virtualKeys)
		if err != nil {
			log.Warn("mcp_server_skipped", zap.String("server", logger.Redact(def.Name)),
				zap.String("error", logger.Redact(err.Error())),
				zap.String("hint", "a box gets only the names that box.secrets lists"))

			continue
		}

		def.Env = env

		if holdsSecret(def) {
			log.Warn("mcp_server_skipped",
				zap.String("server", logger.Redact(def.Name)),
				zap.String("reason", "its definition holds a registered secret; use a name from box.secrets"),
			)

			continue
		}

		servers = append(servers, def)
	}

	return servers
}

func sourceFile(path string, content []byte) sessionwire.SourceFile {
	if path == "" {
		return sessionwire.SourceFile{}
	}

	return sessionwire.SourceFile{
		Name:    strings.TrimSuffix(filepath.Base(path), ".md"),
		Path:    path,
		Content: content,
	}
}

// Expansion must finish before this check, which guards only what the box would receive.
func holdsSecret(server sessionwire.MCPServer) bool {
	texts := append(slices.Collect(maps.Values(server.Env)), slices.Collect(maps.Keys(server.Env))...)
	texts = append(texts, server.Args...)

	return slices.ContainsFunc(append(texts, server.Name, server.Command), func(text string) bool {
		scanner := logger.NewSecretScanner()
		scanner.Write([]byte(text))

		return scanner.Found()
	})
}

func (s *Sources) expandEnv(raw, virtualKeys map[string]string) (map[string]string, error) {
	env := make(map[string]string, len(raw))

	for key, value := range raw {
		expanded, err := s.expand(virtualKeys, value)
		if err != nil {
			return nil, fmt.Errorf("env %q: %w", logger.Redact(key), err)
		}

		env[key] = expanded
	}

	return env, nil
}

func globalSources(
	ctx context.Context,
	directory func() (fs.FS, string, error),
	reader sessionwire.SourceReader,
) []sessionwire.SourceFile {
	dir, path, err := directory()
	if err != nil {
		logSourceRead(ctx, "global_sources_unreadable", err)

		return nil
	}

	files, err := reader(loggedFS{
		files: dir,
		log:   func(err error) { logSourceRead(ctx, "global_source_refused", err) },
	}, ".")
	logSourceRead(ctx, "global_sources_unreadable", err)

	files, err = sessionwire.ReadSkillFolders(files, coagenthome.OpenSkillFolder)
	logSourceRead(ctx, "global_skill_unreadable", err)

	for index := range files {
		files[index].Path = filepath.Join(path, filepath.FromSlash(files[index].Path))
	}

	return files
}

func logSourceRead(ctx context.Context, event string, err error) {
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		logger.Ctx(ctx).Named("agentserver.sources").Warn(event, zap.Error(err))
	}
}

func trimSources(ctx context.Context, sources *sessionwire.Sources) {
	for _, path := range sessionwire.LimitSources(sources) {
		logSourceRead(ctx, "source_limit", fmt.Errorf("left out %s: sources exceed 16 MB", path))
	}
}
