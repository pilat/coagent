package marketplace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
)

const (
	pluginsDirName         = "plugins"
	pluginManifestDirName  = ".claude-plugin"
	pluginManifestFileName = "plugin.json"
)

// repositoryResolver resolves a marketplace URL to a local path
// This abstraction allows for testing without real git operations
type repositoryResolver func(ctx context.Context, url string) (string, error)

func parseGitHubURL(url string) (string, string, error) {
	url = strings.TrimSpace(url)
	url = strings.TrimPrefix(url, "https://")
	url = strings.TrimPrefix(url, "http://")
	url = strings.TrimSuffix(url, "/")

	if !strings.HasPrefix(url, "github.com/") {
		return "", "", fmt.Errorf("invalid GitHub URL: %s (must be github.com/owner/repo)", url)
	}

	path := strings.TrimPrefix(url, "github.com/")

	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return "", "", fmt.Errorf("invalid GitHub URL format: %s (expected: owner/repo)", url)
	}

	owner := parts[0]
	repo := parts[1]

	if owner == "" || repo == "" {
		return "", "", errors.New("invalid GitHub URL: owner and repo cannot be empty")
	}

	if owner == "." || owner == ".." || repo == "." || repo == ".." {
		return "", "", errors.New("invalid GitHub URL: . and .. are not an owner or repo")
	}

	return owner, repo, nil
}

func cacheDir(owner, repo string) (string, error) {
	dir, err := coagenthome.Join(coagenthome.CacheDirName, coagenthome.MarketplacesDirName, owner, repo)
	if err != nil {
		return "", fmt.Errorf("marketplace cache dir: %w", err)
	}

	return dir, nil
}

func processPlugin(repoPath, pluginName string) ([]sourceDir, []sourceDir, error) {
	// Try plugins/{pluginName} first (standard marketplace structure)
	pluginDir := filepath.Join(repoPath, pluginsDirName, pluginName)

	// Fallback to root if not found (alternative structure)
	if _, err := os.Stat(pluginDir); os.IsNotExist(err) {
		pluginDir = filepath.Join(repoPath, pluginName)
	}

	info, err := os.Stat(pluginDir)
	if err != nil || !info.IsDir() {
		return nil, nil, fmt.Errorf("plugin directory not found: %s", pluginDir)
	}

	manifestPath := filepath.Join(pluginDir, pluginManifestDirName, pluginManifestFileName)

	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, nil, fmt.Errorf("reading plugin manifest: %w", err)
	}

	if _, err := parsePluginManifest(string(manifestData)); err != nil {
		return nil, nil, fmt.Errorf("parsing plugin manifest: %w", err)
	}

	var skills []sourceDir

	skillsDir := filepath.Join(pluginDir, config.SkillsDirName)
	if si, err := os.Stat(skillsDir); err == nil && si.IsDir() {
		skills = []sourceDir{{path: skillsDir, pluginName: pluginName, root: repoPath}}
	}

	// Collect agents (try "agents" first, fallback to "commands")
	var agents []sourceDir

	agentsDir := filepath.Join(pluginDir, config.AgentsDirName)
	if si, err := os.Stat(agentsDir); err == nil && si.IsDir() {
		agents = []sourceDir{{path: agentsDir, pluginName: pluginName, root: repoPath}}
	} else {
		commandsDir := filepath.Join(pluginDir, config.CommandsDirName)
		if si, err := os.Stat(commandsDir); err == nil && si.IsDir() {
			agents = []sourceDir{{path: commandsDir, pluginName: pluginName, root: repoPath}}
		}
	}

	return skills, agents, nil
}
