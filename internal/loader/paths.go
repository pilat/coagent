package loader

import (
	"path/filepath"

	"github.com/pilat/coagent/internal/config"
)

func projectConfigDir(cwd string) string {
	return filepath.Join(cwd, config.ProjectConfigDir)
}

func projectSkillsDir(cwd string) string {
	return filepath.Join(projectConfigDir(cwd), config.SkillsDirName)
}

func projectAgentsDir(cwd string) string {
	return filepath.Join(projectConfigDir(cwd), config.AgentsDirName)
}

func projectCoagentSkillsDir(cwd string) string {
	return filepath.Join(cwd, config.ProjectCoagentDir, config.SkillsDirName)
}

func projectCoagentAgentsDir(cwd string) string {
	return filepath.Join(cwd, config.ProjectCoagentDir, config.AgentsDirName)
}

func projectCommandsDir(cwd string) string {
	return filepath.Join(projectConfigDir(cwd), config.CommandsDirName)
}

func projectAgentsSkillsDir(cwd string) string {
	return filepath.Join(cwd, config.AgentsConfigDir, config.SkillsDirName)
}

// projectContextCandidates returns the ordered candidate paths for the project
// context artifact.
func projectContextCandidates(workDir string) []string {
	return []string{
		filepath.Join(workDir, config.AgentsFileName),
		filepath.Join(workDir, config.ContextFileName),
		filepath.Join(projectConfigDir(workDir), config.ContextFileName),
	}
}

// localContextCandidates returns the ordered candidate paths for the local
// context artifact.
func localContextCandidates(workDir string) []string {
	return []string{
		filepath.Join(workDir, config.AgentsLocalFileName),
		filepath.Join(workDir, config.ContextLocalFileName),
	}
}
