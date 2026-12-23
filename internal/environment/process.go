package environment

import (
	"context"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/pilat/coagent/internal/bashsandbox"
	"github.com/pilat/coagent/internal/procexec"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ Agent = (*agentProcess)(nil)

type agentProcess struct {
	process *os.Process
	done    chan struct{}
	err     error
	mounts  []mountIdentity
}

// StartAgent reports launch failures through Done and Err, just like process exits.
func (*svc) StartAgent(tree sessionwire.Tree, token string) Agent {
	a := &agentProcess{done: make(chan struct{})}
	if err := a.start(tree, token); err != nil {
		a.err = err
		close(a.done)
	}

	return a
}

// Done closes only after the process and its stderr copy have ended.
func (a *agentProcess) Done() <-chan struct{} { return a.done }

// Err is available after Done closes.
func (a *agentProcess) Err() error {
	select {
	case <-a.done:
		return a.err
	default:
		return nil
	}
}

// Kill ends the launcher; a boxed agent's PID namespace takes its children with it.
func (a *agentProcess) Kill() {
	if a.process != nil {
		_ = a.process.Kill()
	}
}

// Stale reports replaced mount objects without changing the box or waiting on it.
func (a *agentProcess) Stale() bool {
	for _, mount := range a.mounts {
		if mount.stale() {
			return true
		}
	}

	return false
}

func (a *agentProcess) start(tree sessionwire.Tree, token string) error {
	cfg, err := boxPolicy(tree)
	if err != nil {
		return err
	}

	runner, err := bashsandbox.New(cfg, nil)
	if err != nil {
		return fmt.Errorf("build agent box: %w", err)
	}

	image, err := procexec.OpenImage()
	if err != nil {
		return fmt.Errorf("open running image for agent: %w", err)
	}
	defer image.Close()

	cmd, err := runner.Command(context.Background(), procexec.Request{
		Image:   image,
		Args:    []string{AgentMode},
		WorkDir: cfg.WorkDir,
		Env:     agentEnvironment(cfg.WorkDir),
	})
	if err != nil {
		return fmt.Errorf("prepare agent process: %w", err)
	}
	defer procexec.CloseExtraFiles(cmd)

	a.mounts = captureMounts(cfg.Policy)
	output := newAgentOutput(tree.ProjectID, token)
	cmd.Stdin = strings.NewReader(token)
	cmd.Stderr = output
	cmd.WaitDelay = 5 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start agent process: %w", err)
	}

	a.process = cmd.Process

	go a.wait(cmd.Wait, output)

	return nil
}

func (a *agentProcess) wait(wait func() error, output *agentOutput) {
	defer func() {
		if value := recover(); value != nil {
			a.err = fmt.Errorf("wait for agent process: panic: %v", value)
		}

		close(a.done)
	}()

	err := wait()

	output.finish()

	if err != nil {
		a.err = fmt.Errorf("agent process: %w: %s", err, output.last)
	}
}

func agentEnvironment(workDir string) []string {
	env := os.Environ()
	for index, value := range env {
		if strings.HasPrefix(value, "PWD=") {
			env[index] = "PWD=" + workDir
			return env
		}
	}

	return append(env, "PWD="+workDir)
}
