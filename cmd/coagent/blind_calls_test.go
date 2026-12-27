//go:build integration && linux && amd64

package main

import "golang.org/x/sys/unix"

const agentArgument = "__coagent_agent"

var (
	plainPath       = []pathArgument{{directory: -1, path: 0}}
	atPath          = []pathArgument{{directory: 0, path: 1}}
	blindSocketPath = []pathArgument{{directory: -1, path: 1, socket: true}}

	openFlagArgument = map[int32]int{unix.SYS_OPEN: 1, unix.SYS_OPENAT: 2}

	// Privileged calls are outside the ordinary-user server exercised here.
	pathCalls = map[int32]pathCall{
		unix.SYS_OPEN:              {name: "open", paths: plainPath},
		unix.SYS_OPENAT:            {name: "open", paths: atPath},
		unix.SYS_OPENAT2:           {name: "open", paths: atPath},
		unix.SYS_CREAT:             {name: "create", paths: plainPath},
		unix.SYS_STAT:              {name: "look up", paths: plainPath},
		unix.SYS_LSTAT:             {name: "look up", paths: plainPath},
		unix.SYS_NEWFSTATAT:        {name: "look up", paths: atPath},
		unix.SYS_STATX:             {name: "look up", paths: atPath},
		unix.SYS_ACCESS:            {name: "look up", paths: plainPath},
		unix.SYS_FACCESSAT:         {name: "look up", paths: atPath},
		unix.SYS_FACCESSAT2:        {name: "look up", paths: atPath},
		unix.SYS_READLINK:          {name: "look up", paths: plainPath},
		unix.SYS_READLINKAT:        {name: "look up", paths: atPath},
		unix.SYS_STATFS:            {name: "look up", paths: plainPath},
		unix.SYS_GETXATTR:          {name: "read attribute", paths: plainPath},
		unix.SYS_LGETXATTR:         {name: "read attribute", paths: plainPath},
		unix.SYS_LISTXATTR:         {name: "read attribute", paths: plainPath},
		unix.SYS_LLISTXATTR:        {name: "read attribute", paths: plainPath},
		unix.SYS_SETXATTR:          {name: "write attribute", paths: plainPath},
		unix.SYS_LSETXATTR:         {name: "write attribute", paths: plainPath},
		unix.SYS_REMOVEXATTR:       {name: "write attribute", paths: plainPath},
		unix.SYS_LREMOVEXATTR:      {name: "write attribute", paths: plainPath},
		unix.SYS_NAME_TO_HANDLE_AT: {name: "look up handle", paths: atPath},
		unix.SYS_INOTIFY_ADD_WATCH: {name: "watch", paths: []pathArgument{{directory: -1, path: 1}}},
		unix.SYS_MKDIR:             {name: "create directory", paths: plainPath},
		unix.SYS_MKDIRAT:           {name: "create directory", paths: atPath},
		unix.SYS_MKNOD:             {name: "create node", paths: plainPath},
		unix.SYS_MKNODAT:           {name: "create node", paths: atPath},
		unix.SYS_UNLINK:            {name: "remove", paths: plainPath},
		unix.SYS_UNLINKAT:          {name: "remove", paths: atPath},
		unix.SYS_RMDIR:             {name: "remove", paths: plainPath},
		unix.SYS_RENAME: {
			name:  "rename",
			paths: []pathArgument{{directory: -1, path: 0}, {directory: -1, path: 1}},
		},
		unix.SYS_RENAMEAT: {
			name:  "rename",
			paths: []pathArgument{{directory: 0, path: 1}, {directory: 2, path: 3}},
		},
		unix.SYS_RENAMEAT2: {
			name:  "rename",
			paths: []pathArgument{{directory: 0, path: 1}, {directory: 2, path: 3}},
		},
		unix.SYS_LINK: {
			name:  "link",
			paths: []pathArgument{{directory: -1, path: 0}, {directory: -1, path: 1}},
		},
		unix.SYS_LINKAT: {
			name:  "link",
			paths: []pathArgument{{directory: 0, path: 1}, {directory: 2, path: 3}},
		},
		unix.SYS_SYMLINK:   {name: "link", paths: []pathArgument{{directory: -1, path: 1}}},
		unix.SYS_SYMLINKAT: {name: "link", paths: []pathArgument{{directory: 1, path: 2}}},
		unix.SYS_CHMOD:     {name: "change mode", paths: plainPath},
		unix.SYS_FCHMODAT:  {name: "change mode", paths: atPath},
		unix.SYS_FCHMODAT2: {name: "change mode", paths: atPath},
		unix.SYS_CHOWN:     {name: "change owner", paths: plainPath},
		unix.SYS_LCHOWN:    {name: "change owner", paths: plainPath},
		unix.SYS_FCHOWNAT:  {name: "change owner", paths: atPath},
		unix.SYS_TRUNCATE:  {name: "truncate", paths: plainPath},
		unix.SYS_UTIME:     {name: "change times", paths: plainPath},
		unix.SYS_UTIMES:    {name: "change times", paths: plainPath},
		unix.SYS_UTIMENSAT: {name: "change times", paths: atPath},
		unix.SYS_FUTIMESAT: {name: "change times", paths: atPath},
		unix.SYS_CHDIR:     {name: "enter", paths: plainPath},
		unix.SYS_EXECVE:    {name: "execute", paths: plainPath},
		unix.SYS_EXECVEAT:  {name: "execute", paths: atPath},
		unix.SYS_BIND:      {name: "bind socket", paths: blindSocketPath},
		unix.SYS_CONNECT:   {name: "connect socket", paths: blindSocketPath},
	}
)

type pathArgument struct {
	directory int
	path      int
	socket    bool
}

type pathCall struct {
	name  string
	paths []pathArgument
}
