package environment

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "__coagent_box_zone" {
		_, offset := time.Now().Zone()
		if _, err := fmt.Fprintf(os.Stdout, "%s %d\n", time.Local, offset); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	}
	if len(os.Args) == 5 && os.Args[1] == AgentMode {
		os.Exit(runBoxProbe())
	}
	if len(os.Args) == 4 && os.Args[1] == CommandMode {
		os.Exit(runCommandProbe())
	}
	if err := os.Setenv("DOCKER_HOST", "unix:///coagent-test-no-engine.sock"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func runBoxProbe() int {
	if _, err := os.Stdout.WriteString(AgentReady); err != nil {
		return 2
	}
	token, err := io.ReadAll(os.Stdin)
	if err != nil {
		return 2
	}
	command := exec.Command("sh", "-c", strings.TrimPrefix(string(token), "sh:"))
	command.Stdout = os.Stderr
	command.Stderr = os.Stderr
	err = command.Run()
	if err == nil {
		return 0
	}
	if command.ProcessState != nil {
		return command.ProcessState.ExitCode()
	}
	fmt.Fprintln(os.Stderr, err)
	return 3
}

func runCommandProbe() int {
	if _, err := os.Stdout.WriteString(AgentReady); err != nil {
		return 2
	}
	if os.Getenv(commandProbeHold) != "" {
		time.Sleep(time.Minute)
	}
	input, err := ReadCommandInput(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	command := exec.Command("sh", "-c", input.Script)
	command.Dir = input.WorkDir
	command.Env = os.Environ()
	for name, value := range input.Environment {
		command.Env = append(command.Env, name+"="+value)
	}
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	_ = command.Run()
	if _, err := fmt.Fprintf(
		os.Stdout,
		"%s%0*d",
		input.Ending,
		CommandStatusDigits,
		command.ProcessState.ExitCode(),
	); err != nil {
		return 2
	}
	return 0
}
