//go:build integration && linux && amd64

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	sideUnknown side = iota
	sideServer
	sideServerChild
	sideAgent
	sideCreation
	sideBoxCheck
)

type side int

type processIdentity struct {
	pid   int
	start string
}

func (s side) String() string {
	return [...]string{"unattributed process", "server", "server's child", "agent", "worktree creation", "box check"}[s]
}

func (b *blindfold) attribute(task int) side {
	identity, parent, ok := blindProcessOf(task)
	if !ok {
		return sideUnknown
	}
	if identity.pid == b.server {
		return sideServer
	}
	for at := identity; ; {
		if who, seen := b.known[at]; seen {
			b.known[identity] = who
			return who
		}
		if parent == b.server {
			who := b.directChild(at.pid)
			if who == sideAgent || who == sideCreation {
				b.known[at] = who
				b.known[identity] = who
			}
			return who
		}
		at, parent, ok = blindProcessOf(parent)
		if !ok || at.pid <= 1 {
			return sideUnknown
		}
	}
}

func (b *blindfold) directChild(pid int) side {
	line, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	// A fresh child may not have published argv yet; inspect it again on its next call.
	if err != nil || len(line) == 0 {
		return sideServerChild
	}
	argv := strings.Split(strings.TrimSuffix(string(line), "\x00"), "\x00")
	if isBlindAgent(argv) {
		return sideAgent
	}
	if len(b.creation) > 0 && slices.Equal(argv, b.creation[0]) {
		b.creation = b.creation[1:]
		return sideCreation
	}
	if isBoxCheck(argv) {
		return sideBoxCheck
	}
	return sideServerChild
}

func isBlindAgent(argv []string) bool {
	if len(argv) == 2 && argv[0] == "coagent" && argv[1] == agentArgument {
		return true
	}
	return len(argv) >= 3 && filepath.Base(argv[0]) == "bwrap" &&
		argv[len(argv)-2] == "/dev/coagent" && argv[len(argv)-1] == agentArgument
}

func isBoxCheck(argv []string) bool {
	if len(argv) < 5 || filepath.Base(argv[0]) != "bwrap" {
		return false
	}
	command := argv[len(argv)-4:]
	return command[0] == "--" && filepath.Base(command[1]) == "bash" && command[2] == "-c" && command[3] == ":"
}

func blindProcessOf(task int) (processIdentity, int, bool) {
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", task))
	if err != nil {
		return processIdentity{}, 0, false
	}
	pid := blindStatusField(status, "\nTgid:\t")
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return processIdentity{}, 0, false
	}
	// The command field may contain spaces and parentheses; fields after its last ')' are stable.
	_, rest, found := strings.Cut(string(stat), ") ")
	if last := strings.LastIndex(string(stat), ") "); last >= 0 {
		rest = string(stat)[last+2:]
	}
	fields := strings.Fields(rest)
	if !found || len(fields) < 20 {
		return processIdentity{}, 0, false
	}
	return processIdentity{pid: pid, start: fields[19]}, blindStatusField(status, "\nPPid:\t"), true
}

func blindStatusField(status []byte, name string) int {
	_, rest, _ := bytes.Cut(status, []byte(name))
	line, _, _ := bytes.Cut(rest, []byte("\n"))
	value, _ := strconv.Atoi(string(line))
	return value
}
