package main

import "regexp"

const syscallNames = "[A-Z][A-Z0-9_]*|Errno|Signal|" +
	"Kill|Wait4|WaitStatus|Rusage|Setsid|Setpgid|Getpgid|Getpid|Getppid|" +
	"Getuid|Geteuid|Getgid|Getegid|" +
	"Getrlimit|Setrlimit|Rlimit|Timespec|Timeval|" +
	"Pipe2|Socketpair|Close|CloseOnExec|SetNonblock|Ucred|" +
	"Stat_t|Statfs_t|Flock_t|SysProcAttr"

var (
	harmless = map[string]*regexp.Regexp{
		"os": regexp.MustCompile(
			"^(Args|DevNull|DirEntry|Environ|Err[A-Z][A-Za-z]*|Executable|Exit|File|FileInfo|FileMode|" +
				"Get[a-z]*id|Interrupt|Is(Exist|NotExist|Permission|PathSeparator|Timeout)|Kill|Mode[A-Za-z]*|" +
				"O_[A-Z]+|PathError|Signal|Std(err|in|out)|UserHomeDir|" +
				"Hostname|Pipe|TempDir|UserCacheDir|UserConfigDir|Getpagesize|" +
				"Process|ProcessState|FindProcess|ProcAttr|" +
				"Getenv|LookupEnv|Setenv|Unsetenv|Clearenv|Expand|ExpandEnv|" +
				"SameFile|SyscallError|NewSyscallError|LinkError|PathSeparator|PathListSeparator)$",
		),
		"path/filepath": regexp.MustCompile(
			"^(Abs|Base|Clean|Dir|Ext|FromSlash|IsAbs|IsLocal|Join|Match|Rel|Separator|SkipAll|SkipDir|Split|ToSlash|" +
				"SplitList|VolumeName|Localize|ErrBadPattern|WalkFunc)$",
		),
		"syscall": regexp.MustCompile("^(" + syscallNames + "|Credential|Conn|RawConn)$"),
		"golang.org/x/sys/unix": regexp.MustCompile("^(" + syscallNames +
			"|Waitid|Siginfo|Prctl|" +
			"ClockGettime|" +
			"Poll|PollFd|" +
			"Statx_t|StatxTimestamp|OpenHow)$"),
		"os/exec":              regexp.MustCompile("^(Err[A-Z][A-Za-z]*|Error|ExitError)$"),
		"internal/sessionfile": regexp.MustCompile("^(Err[A-Z][A-Za-z]*|File|Inspected|NamesInput|Note)$"),
		"internal/sandboxpolicy": regexp.MustCompile(
			"^(Action|Entry|Kind|Mode|ObjectKind|Policy|ProjectRules|Request|Rule|Section)[A-Za-z]*$",
		),
	}
	counted = map[string]*regexp.Regexp{
		"net/http":        regexp.MustCompile("^(Dir|FileServer|ServeFile)$"),
		"crypto/tls":      regexp.MustCompile("^LoadX509KeyPair$"),
		"database/sql":    regexp.MustCompile("^Open"),
		"internal/config": regexp.MustCompile("^Load[A-Z]"),
	}
	chargedImports = regexp.MustCompile("^(C|archive/zip|debug/.*|go/(build|parser)|io/ioutil|plugin)$")
	exempt         = map[string]bool{"internal/coagenthome": true, "internal/config": true}
)
