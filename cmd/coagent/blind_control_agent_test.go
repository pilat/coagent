//go:build integration && linux && amd64

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

func blindControlAgent() error {
	if _, err := io.WriteString(os.Stdout, environment.AgentReady); err != nil {
		return err
	}
	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("read control project: %w", err)
	}
	project := string(input)
	label := "agent"
	content, err := os.ReadFile(filepath.Join(project, "AGENTS.md"))
	if err != nil {
		return fmt.Errorf("agent read: %w", err)
	}
	if string(content) != "project instructions" {
		return fmt.Errorf("agent read: %q", content)
	}
	if err := os.WriteFile(filepath.Join(project, label), []byte("agent write"), 0o600); err != nil {
		return fmt.Errorf("agent write: %w", err)
	}
	git := exec.Command("git", "status", "--short")
	git.Dir = project
	output, err := git.CombinedOutput()
	if err != nil {
		return fmt.Errorf("agent git: %q, %w", output, err)
	}
	if !bytes.Contains(output, []byte(label)) {
		return fmt.Errorf("agent git: %q", output)
	}
	box := exec.Command("bwrap", "--die-with-parent", "--unshare-user", "--unshare-pid",
		"--ro-bind", "/", "/", "--proc", "/proc", "--dev", "/dev", "--",
		"bash", "-c", "cat AGENTS.md")
	box.Dir = project
	output, err = box.CombinedOutput()
	if err != nil {
		return fmt.Errorf("agent nested box: %q, %w", output, err)
	}
	if string(output) != "project instructions" {
		return fmt.Errorf("agent nested box: %q", output)
	}
	fmt.Printf("agent %s: read, write, git, nested box succeeded\n", label)
	return nil
}

func blindControlStartAgent(project string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	service := environment.New(nil)
	if err := service.PrepareBoxes(ctx); err != nil {
		return err
	}
	program := service.StartAgent(sessionwire.Tree{ProjectID: 1, WorkDir: project}, project)
	select {
	case <-program.Done():
		return program.Err()
	case <-ctx.Done():
		program.Kill()
		select {
		case <-program.Done():
		case <-time.After(5 * time.Second):
			return fmt.Errorf("control agent did not end")
		}
		return ctx.Err()
	}
}
