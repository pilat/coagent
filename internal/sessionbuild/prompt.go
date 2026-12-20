package sessionbuild

import (
	"fmt"
	"runtime"

	"github.com/pilat/coagent/internal/git"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/registry"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionprompt"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/tool/builtin"
)

func preparePrompt(
	in BuildInput,
	cfg registry.AgentTypeConfig,
	skills []*loader.Skill,
	todos *todo.Service,
	reg *tool.Registry,
	stack *builtin.Stack,
	facts session.ModelFacts,
) *sessionprompt.Builder {
	prompt := buildPrompt(in, cfg, skills, facts)

	prompt.Todos = todos

	prompt.WorkDir = in.Tree.WorkDir
	if !cfg.OmitProjectContext {
		prompt.GitClient = confineGitClient(in.GitClient, stack)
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
	)

	prompt := sessionprompt.NewBuilder(base, facts.PromptSection, skills...)
	prompt.SetNativeSearch(facts.NativeSearch)

	return prompt
}

func confineGitClient(client git.Client, stack *builtin.Stack) git.Client {
	if client != nil && stack.SandboxedGit() != nil {
		return stack.SandboxedGit()
	}

	return client
}
