//go:build integration

package scripts

import "strings"

const ratchetStandardImports = "import (\n\t\"os\"\n\t\"os/exec\"\n\t\"path/filepath\"\n\t\"syscall\"\n)\n"

var ratchetCountedCases = []ratchetCase{
	{
		name: "external alias",
		code: "import h \"net/http\"",
	},
	{
		name: "config alias",
		code: "import cfg \"github.com/pilat/coagent/internal/config\"",
	},
	{
		name:  "multiple external selectors",
		code:  ratchetBody("import \"net/http\"", "http.ServeFile(w, r, p); template.ParseFiles(p)"),
		count: 2,
	},
	{
		name:  "function value",
		code:  ratchetStandardImports + "var f = os.ReadFile",
		count: 1,
	},
	{
		name:  "line break",
		code:  ratchetStandardImports + "var x = os.\n\tOpen(p)",
		count: 1,
	},
	{
		name: "block alias",
		code: "import (\n\tstdos \"os\"\n)",
	},
	{
		name: "single alias",
		code: "import stdos \"os\"",
	},
	{
		name:          "dot import",
		code:          "import . \"os\"",
		dotRefuseLine: 1,
	},
	{
		name:  "walk",
		code:  ratchetBody(ratchetStandardImports, "filepath.WalkDir(p, fn)"),
		count: 1,
	},
	{
		name:  "eval symlinks",
		code:  ratchetBody(ratchetStandardImports, "filepath.EvalSymlinks(p)"),
		count: 1,
	},
	{
		name:  "stat",
		code:  ratchetBody(ratchetStandardImports, "os.Stat(p)"),
		count: 1,
	},
	{
		name:  "syscall",
		code:  ratchetBody(ratchetStandardImports, "syscall.Open(p, 0, 0)"),
		count: 1,
	},
	{
		name:  "unix",
		code:  ratchetBody("import \"golang.org/x/sys/unix\"", "unix.Openat(1, p, 0, 0)"),
		count: 1,
	},
	{
		name:  "root",
		code:  ratchetBody(ratchetStandardImports, "os.OpenRoot(p)"),
		count: 1,
	},
	{
		name:  "root method",
		code:  ratchetStandardImports + "var fn = (*os.Root).Open",
		count: 1,
	},
	{
		name:  "exec",
		code:  ratchetBody(ratchetStandardImports, "exec.Command(\"git\")"),
		count: 1,
	},
	{
		name:  "dir fs",
		code:  ratchetBody(ratchetStandardImports, "os.DirFS(p)"),
		count: 1,
	},
	{
		name:  "new os function",
		code:  ratchetBody(ratchetStandardImports, "os.CopyFS(p, f)"),
		count: 1,
	},
	{
		name:  "glob",
		code:  ratchetBody(ratchetStandardImports, "filepath.Glob(p)"),
		count: 1,
	},
	{
		name:  "git",
		code:  ratchetUses("git", "git.New().Branch(ctx, p)"),
		count: 1,
	},
	{
		name: "git alias",
		code: "import g \"github.com/pilat/coagent/internal/git\"",
	},
	{
		name:  "sessionfile",
		code:  ratchetUses("sessionfile", "sessionfile.Inspect(1, p, nil)"),
		count: 1,
	},
	{
		name:  "sandboxpolicy",
		code:  ratchetUses("sandboxpolicy", "sandboxpolicy.Compile(r)"),
		count: 1,
	},
	{
		name:  "bashsandbox",
		code:  ratchetUses("bashsandbox", "bashsandbox.New(c)"),
		count: 1,
	},
	{
		name:  "safefile",
		code:  ratchetUses("safefile", "safefile.New(p, d)"),
		count: 1,
	},
	{
		name:  "builtin",
		code:  ratchetUses("tool/builtin", "builtin.NewReadTool(p)"),
		count: 1,
	},
	{
		name:  "config",
		code:  ratchetUses("config", "config.LoadSecretsFrom(p)"),
		count: 1,
	},
	{
		name:  "serve file",
		code:  ratchetBody("import \"net/http\"", "http.ServeFile(w, r, p)"),
		count: 1,
	},
	{
		name:  "parse files",
		code:  ratchetBody("", "template.ParseFiles(p)"),
		count: 1,
	},
	{
		name:  "linkname",
		code:  "//go:linkname open os.Open",
		count: 1,
	},
	{
		name:  "ioutil",
		code:  "import (\n\t\"io/ioutil\"\n)",
		count: 1,
	},
	{
		name:  "cgo",
		code:  "import \"C\"",
		count: 1,
	},
	{
		name:  "import comment",
		code:  ratchetBody("import (\n\t\"github.com/pilat/coagent/internal/git\" // why\n)", "git.New()"),
		count: 1,
	},
	{
		name: "alias comment",
		code: "import (\n\tx \"os\" // why\n)",
	},
	{
		name:  "quoted comment",
		code:  ratchetBody(ratchetStandardImports, "\tf = os.ReadFile // \"x\""),
		count: 1,
	},
	{
		name: "import block comment",
		code: "import (\n\t\"github.com/pilat/coagent/internal/git\" /* why */\n)",
	},
	{
		name: "alias block comment",
		code: "import (\n\tx \"os\" /* why */\n)",
	},
	{
		name: "unreadable import",
		code: "import /* why */ \"os\"",
	},
	{
		name:  "command literal",
		code:  ratchetBody(ratchetStandardImports, "(&exec.Cmd{Dir: p}).Run()"),
		count: 1,
	},
}

var ratchetFreeCases = []ratchetCase{
	{
		name: "errors and lexical paths",
		code: ratchetBody(ratchetStandardImports, "_ = errors.Is(err, os.ErrNotExist) || filepath.Base(p) == x"),
	},
	{
		name: "note",
		code: ratchetUses("sessionfile", "sessionfile.Note(\"\", nil)"),
	},
	{
		name: "rule",
		code: ratchetUses("sandboxpolicy", "var r sandboxpolicy.Rule"),
	},
	{
		name: "errno",
		code: ratchetBody(ratchetStandardImports, "errors.Is(err, syscall.ECONNRESET)"),
	},
	{
		name: "comment",
		code: "\t// os.Open is refused here",
	},
	{
		name: "home names",
		code: ratchetUses("coagenthome", "coagenthome.Join(\"x\")"),
	},
	{
		name: "global context",
		code: ratchetUses("coagenthome", "coagenthome.ReadGlobalContext()"),
	},
	{
		name: "plain import",
		code: "import \"path/filepath\"",
	},
	{
		name: "variable",
		code: ratchetBody("", "agent.Stop()"),
	},
}

type ratchetCase struct {
	name          string
	code          string
	count         int
	dotRefuseLine int
	fullSource    bool
}

func ratchetCases() []ratchetCase {
	cases := append(ratchetCountedCases, ratchetFreeCases...)
	cases = append(cases, ratchetRegressionCases...)
	return append(cases, ratchetImportCases...)
}

func ratchetUses(name, code string) string {
	return ratchetBody("import \"github.com/pilat/coagent/internal/"+name+"\"", code)
}

func ratchetBody(imports, body string) string {
	return imports + "\nfunc fixture() {\n" + body + "\n}\n"
}

func (c ratchetCase) source(name string) string {
	if c.fullSource {
		return strings.Replace(c.code, "package daemon", "package "+name, 1) + "\n"
	}
	return "package " + name + "\n" + c.code + "\n"
}
