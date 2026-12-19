package agentserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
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

// SecretReferences resolves one configured reference without exposing the map.
type SecretReferences interface {
	Expand(value string) (string, error)
}

// Sources gathers server-owned inputs without choosing a path from an agent request.
type Sources struct {
	marketplaces Marketplaces
	mcpServers   MCPServers
	secrets      SecretReferences
}

// NewSources keeps secret expansion on the server beside the registry.
func NewSources(marketplaces Marketplaces, mcpServers MCPServers, secrets SecretReferences) *Sources {
	return &Sources{
		marketplaces: marketplaces,
		mcpServers:   mcpServers,
		secrets:      secrets,
	}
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

	data, err := encode(s.sources.load(ctx, record.ProjectID), nil)
	if err != nil {
		return nil, err
	}

	return &agentv1.LoadSourcesResponse{Sources: data}, nil
}

func (s *Sources) load(ctx context.Context, projectID int64) sessionwire.Sources {
	var sources sessionwire.Sources

	skills, subagents := s.marketplaces.Sources(ctx)
	sources.Skills = skills
	sources.Subagents = subagents

	path, content, err := coagenthome.ReadGlobalContext()
	logSourceRead(ctx, "global_context_unreadable", err)

	sources.Context = sourceFile(path, content)

	sources.Skills = append(sources.Skills, globalSources(ctx, coagenthome.GlobalSkills, sessionwire.ReadSkillFiles)...)
	sources.Subagents = append(
		sources.Subagents,
		globalSources(ctx, coagenthome.GlobalSubagents, sessionwire.ReadSubagentFiles)...)

	settingsPath, settingsContent, settingsErr := coagenthome.ReadSettings()
	logSourceRead(ctx, "hook_settings_unreadable", settingsErr)

	if settingsErr == nil {
		sources.HookSettings = sourceFile(settingsPath, settingsContent)
	}

	sources.MCPServers = s.launchable(ctx, projectID)

	return sources
}

// One unresolvable server must not prevent the remaining session tools from starting.
func (s *Sources) launchable(ctx context.Context, projectID int64) []sessionwire.MCPServer {
	log := logger.Ctx(ctx).Named("session.mcp")

	defs, err := s.mcpServers.ListForProject(ctx, projectID)
	if err != nil {
		log.Warn("mcp_registry_read_failed", zap.Int64("project", projectID), zap.Error(err))

		return nil
	}

	var servers []sessionwire.MCPServer

	for _, def := range defs {
		env, err := expandEnv(s.secrets, def.Env)
		if err != nil {
			// Expansion errors identify variables without exposing their values.
			log.Warn("mcp_server_skipped", zap.String("server", def.Name), zap.Error(err))

			continue
		}

		def.Env = env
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

func expandEnv(secrets SecretReferences, raw map[string]string) (map[string]string, error) {
	env := make(map[string]string, len(raw))

	for key, value := range raw {
		expanded, err := secrets.Expand(value)
		if err != nil {
			return nil, fmt.Errorf("env %q: %w", key, err)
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

	files, err := reader(dir, ".")
	logSourceRead(ctx, "global_sources_unreadable", err)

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
