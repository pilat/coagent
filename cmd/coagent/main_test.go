package main

import (
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/pilat/coagent/internal/boxssh"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/processsupervisor"
)

var binaryBuild struct {
	once sync.Once
	dir  string
	path string
	err  error
}

func TestMain(m *testing.M) {
	if handled, code := runBlindMode(); handled {
		os.Exit(code)
	}
	if handled, err := processsupervisor.RunGuardian(os.Args[1:]); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	boxModes := []string{environment.AgentMode, environment.CommandMode, boxssh.ConnectMode}
	if len(os.Args) > 1 && slices.Contains(boxModes, os.Args[1]) {
		os.Exit(run())
	}
	if err := os.Setenv("DOCKER_HOST", "unix:///coagent-test-no-engine.sock"); err != nil {
		panic(err)
	}
	code := m.Run()
	if binaryBuild.dir != "" {
		_ = os.RemoveAll(binaryBuild.dir)
	}
	os.Exit(code)
}
