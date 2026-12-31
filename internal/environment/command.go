package environment

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/config"
)

const (
	// CommandMode is the private process mode that carries out one command. Its arguments are the egress socket and
	// the loopback address of the relay; everything else arrives on standard input, after AgentReady.
	CommandMode = "__coagent_command"
	// CommandStatusDigits bounds the status record following the random ending marker.
	CommandStatusDigits = 3

	commandTokenLength = 64
	// JSON may write one byte as six, and a program's environment holds less than two megabytes.
	maxCommandInput = 12 << 20
)

// commandPrograms names the interpreters supported in the box.
var commandPrograms = map[string]string{
	"bash":    "-c",
	"python3": "-c",
	"node":    "-e",
}

// Command is a script and the program that runs it. Environment is added to what every program of the box gets.
type Command struct {
	Program     string            `json:"program"`
	Script      string            `json:"script"`
	Environment map[string]string `json:"environment"`
}

// CommandInput is the document that command mode reads. The mode writes Ending after the command's own output.
type CommandInput struct {
	Command

	Token   string `json:"token"`
	WorkDir string `json:"work_dir"`
	Ending  string `json:"ending"`
}

// ReadCommandInput reads the one document up to the end of input.
func ReadCommandInput(source io.Reader) (CommandInput, error) {
	var input CommandInput

	data, err := io.ReadAll(io.LimitReader(source, maxCommandInput+1))
	if err != nil {
		return CommandInput{}, fmt.Errorf("read the command: %w", err)
	}

	if len(data) > maxCommandInput {
		return CommandInput{}, errors.New("the command and its variables are too large")
	}

	if err := json.Unmarshal(data, &input); err != nil {
		return CommandInput{}, fmt.Errorf("decode the command: %w", err)
	}

	if len(input.Token) != commandTokenLength {
		return CommandInput{}, errors.New("command mode requires one tree token")
	}

	return input, input.check()
}

// Arguments follow the program and hand it the script.
func (c Command) Arguments() []string {
	return []string{commandPrograms[c.Program], c.Script}
}

func (input CommandInput) encode() (string, error) {
	if err := input.check(); err != nil {
		return "", err
	}

	data, err := json.Marshal(input)
	if err != nil {
		return "", fmt.Errorf("encode the command: %w", err)
	}

	if len(data) > maxCommandInput {
		return "", errors.New("the command and its variables are too large")
	}

	return string(data), nil
}

func (c Command) check() error {
	if commandPrograms[c.Program] == "" {
		programs := slices.Sorted(maps.Keys(commandPrograms))

		return fmt.Errorf("program %q is not one of %s", c.Program, strings.Join(programs, ", "))
	}

	if strings.ContainsRune(c.Script, 0) {
		return errors.New("the script holds a NUL byte")
	}

	for name, value := range c.Environment {
		switch {
		case name == "" || strings.ContainsAny(name, "=\x00"):
			return fmt.Errorf("%q is not the name of an environment variable", name)
		// Another tree mark would hide the command's processes from the end of its tree.
		case config.ReservedInBox(name) || name == "LD_PRELOAD" || name == "LD_LIBRARY_PATH" ||
			name == "BASH_ENV" || name == "ENV" || strings.HasPrefix(name, "BASH_FUNC_"):
			return fmt.Errorf("variable %s is reserved for the box", name)
		case strings.ContainsRune(value, 0):
			return fmt.Errorf("variable %s holds a NUL byte", name)
		}
	}

	return nil
}
