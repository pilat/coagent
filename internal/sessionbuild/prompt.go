package sessionbuild

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionprompt"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
)

// boxPrompt tells the model what its tools cannot show it about the project's box.
const boxPrompt = "\n- You work in the project's own Docker container, shared with the project's other sessions. " +
	"It has the project's folder and none of the operator's other files or programs." +
	"\n- It reaches public hosts over HTTP and HTTPS through the proxy that the proxy variables name; private and local addresses of the operator are refused. " +
	"Programs that ignore the variables need explicit proxy settings." +
	" Use `ssh`, `scp`, `sftp`, `rsync -e ssh` or Git over SSH with the names in `/etc/ssh/ssh_config.d/00-coagent.conf` if it exists. These names need no key or extra settings in the box." +
	" Git SSH addresses of the secrets' hosts are rewritten to HTTPS." +
	"\n- Variables whose value starts with `coagent-virtual-` stand in for secrets. Use them as they are, over HTTPS to the hosts the operator chose." +
	"\n- Install packages with `sudo apt-get`; they stay in the container. " +
	"Never use `sudo` on files in the project's folder: they belong to the operator, and root would take them over."

// The box holds nothing above the project's folder, so a repository that starts higher up is not in it.
const partialRepositoryPrompt = "\n- The project's folder is not the root of a Git repository. If it is part of one, " +
	"`git` does not work here: the operator has to open the repository's root as the project."

func preparePrompt(
	in BuildInput,
	cfg registry.AgentTypeConfig,
	skills []*loader.Skill,
	todos *todo.Service,
	reg *tool.Registry,
	facts session.ModelFacts,
) *sessionprompt.Builder {
	prompt := buildPrompt(in, cfg, skills, facts)

	prompt.Todos = todos

	prompt.WorkDir = in.Tree.WorkDir
	if !cfg.OmitProjectContext {
		prompt.GitClient = in.GitClient
	}

	prompt.RefreshToolsSection(reg)

	if hasSkillLoader(reg) {
		prompt.SetSkillsSection(sessionprompt.BuildSkillsSection(in.Loader))
	}

	if reg.Get(tool.IDTask) != nil {
		prompt.SetSubagentsSection(sessionprompt.BuildSubagentsSection(in.Loader, registry.Reserved))
	}

	return prompt
}

func buildPrompt(
	in BuildInput,
	cfg registry.AgentTypeConfig,
	skills []*loader.Skill,
	facts session.ModelFacts,
) *sessionprompt.Builder {
	base := cfg.Prompt + fmt.Sprintf(
		"\n\n# Environment\n- Working directory: %s\n- Platform: %s/%s\n- Timestamped user input is prefixed with `[+elapsed DOW YYYY-MM-DD HH:MM ZONE ±HH:MM]`, where `+elapsed` is optional. Use it for temporal reasoning.",
		in.Tree.WorkDir,
		runtime.GOOS,
		runtime.GOARCH,
	) + boxPrompt

	// A worktree or a submodule has a file there, which names a folder outside the box.
	if info, err := os.Lstat(filepath.Join(in.Tree.WorkDir, ".git")); err != nil || !info.IsDir() {
		base += partialRepositoryPrompt
	}

	prompt := sessionprompt.NewBuilder(base, facts.PromptSection, skills...)
	prompt.SetNativeSearch(facts.NativeSearch)

	return prompt
}
