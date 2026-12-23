//go:build integration

package scripts

const ratchetStandardImports = "import (\n\t\"os\"\n\t\"os/exec\"\n\t\"path/filepath\"\n\t\"syscall\"\n)\n"

var ratchetCountedCases = []ratchetCase{
	{
		name:  "escaped import path",
		code:  ratchetBody(`import "o\x73"`, "os.ReadFile(p)"),
		count: 1,
	},
	{
		name:  "named descriptor wrapper stays counted",
		code:  ratchetBody("import \"os\"", "os.NewFile(fd, p)"),
		count: 1,
	},
	{
		name:  "http path handlers",
		code:  ratchetBody("import \"net/http\"", "http.Dir(p); http.FileServer(fs); http.ServeFile(w, r, p)"),
		count: 3,
	},
	{
		name:  "directory descriptor and name",
		code:  ratchetBody("import \"golang.org/x/sys/unix\"", "unix.Openat2(fd, p, &unix.OpenHow{})"),
		count: 1,
	},
	{
		name: "uncertain syscall names stay counted",
		code: ratchetBody(
			"import \"syscall\"",
			"syscall.RawSyscall(0, 0, 0, 0); syscall.Futimes(fd, tv)",
		),
		count: 2,
	},
	{
		name:  "working directory still reads paths",
		code:  ratchetBody("import \"os\"", "os.Getwd()"),
		count: 1,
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
		name:  "command literal",
		code:  ratchetBody(ratchetStandardImports, "(&exec.Cmd{Dir: p}).Run()"),
		count: 1,
	},
}

var ratchetFreeCases = []ratchetCase{
	{
		name: "unix clocks and limits",
		code: ratchetBody(
			"import \"golang.org/x/sys/unix\"",
			"unix.Getrlimit(0, nil); unix.ClockGettime(0, nil); var clock unix.Timeval",
		),
	},
	{
		name: "constant families stay harmless",
		code: "import (\"syscall\"; \"golang.org/x/sys/unix\")\nvar err = syscall.EIO\nvar flags = unix.O_EXCL",
	},
	{
		name: "exec errors",
		code: "import \"os/exec\"\nvar err = exec.ErrWaitDelay\nvar failure *exec.ExitError",
	},
	{
		name: "harmless os names",
		code: ratchetBody(
			"import \"os\"",
			"os.Hostname(); os.Pipe(); os.TempDir(); os.Getpagesize(); os.FindProcess(1); var p os.Process",
		),
	},
	{
		name: "harmless filepath names",
		code: ratchetBody("import \"path/filepath\"", "filepath.SplitList(p); filepath.Localize(p)"),
	},
	{
		name: "harmless syscall process names",
		code: ratchetBody(
			"import \"syscall\"",
			"syscall.Kill(1, 0); syscall.Wait4(1, nil, 0, nil); syscall.Getpid(); syscall.Setsid()",
		),
	},
	{
		name: "harmless unix process names and types",
		code: ratchetBody(
			"import \"golang.org/x/sys/unix\"",
			"unix.Kill(1, 0); unix.Waitid(0, 0, nil, 0, nil); unix.Prctl(0); var how unix.OpenHow",
		),
	},
	{
		name: "http filesystem values",
		code: ratchetBody("import \"net/http\"", "http.FileServerFS(fs); http.ServeFileFS(w, r, fs, p)"),
	},
	{
		name: "shared package without path calls",
		code: ratchetUses("logger", "logger.Named(p)"),
	},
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

var ratchetTransitiveCases = []ratchetCase{
	{
		name:  "transitive shared call",
		code:  ratchetUses("loader", "loader.New().LoadAgentsMD(p)"),
		count: 1,
	},
	{
		name:  "deeper shared call",
		code:  ratchetUses("wrapper", "wrapper.New()"),
		count: 1,
	},
	{
		name:  "new os names stay counted",
		code:  ratchetBody("import \"os\"", "os.HostnameFuture()"),
		count: 1,
	},
}

type ratchetCase struct {
	name          string
	code          string
	count         int
	dotRefuseLine int
}

func ratchetCases() []ratchetCase {
	cases := append(ratchetCountedCases, ratchetFreeCases...)
	cases = append(cases, ratchetRegressionCases...)
	cases = append(cases, ratchetTransitiveCases...)
	return append(cases, ratchetImportCases...)
}

func ratchetUses(name, code string) string {
	return ratchetBody("import \"github.com/pilat/coagent/internal/"+name+"\"", code)
}

func ratchetBody(imports, body string) string {
	return imports + "\nfunc fixture() {\n" + body + "\n}\n"
}

func (c ratchetCase) source(name string) string {
	return "package " + name + "\n" + c.code + "\n"
}
