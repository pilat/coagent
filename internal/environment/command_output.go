package environment

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/pilat/coagent/internal/logger"
)

const maxCommandError = 1024

// commandOutput passes a command's output on without the ending, which says that the command ended by itself.
type commandOutput struct {
	next   io.Writer
	ending string
	held   []byte
}

// commandErrors passes standard error on and keeps its end for the error of a command that did not run.
type commandErrors struct {
	next io.Writer
	tail []byte
}

// Write holds back only what may be the beginning of the ending.
func (o *commandOutput) Write(data []byte) (int, error) {
	o.held = append(o.held, data...)

	keep := min(len(o.held), len(o.ending)+CommandStatusDigits)
	for !o.prefix(o.held[len(o.held)-keep:]) {
		keep--
	}

	if err := o.pass(len(o.held) - keep); err != nil {
		return 0, err
	}

	return len(data), nil
}

func (o *commandOutput) ended() bool {
	return len(o.held) == len(o.ending)+CommandStatusDigits && o.prefix(o.held)
}

func (o *commandOutput) status() int {
	status, _ := strconv.Atoi(string(o.held[len(o.ending):]))

	return status
}

func (o *commandOutput) prefix(data []byte) bool {
	if len(data) <= len(o.ending) {
		return strings.HasPrefix(o.ending, string(data))
	}

	if !strings.HasPrefix(string(data), o.ending) {
		return false
	}

	return strings.Trim(string(data[len(o.ending):]), "0123456789") == ""
}

func (o *commandOutput) flush() error { return o.pass(len(o.held)) }

func (o *commandOutput) pass(count int) error {
	if count == 0 {
		return nil
	}

	if _, err := o.next.Write(o.held[:count]); err != nil {
		return fmt.Errorf("pass output on: %w", err)
	}

	o.held = append(o.held[:0], o.held[count:]...)

	return nil
}

// Write keeps the last bytes.
func (o *commandErrors) Write(data []byte) (int, error) {
	limit := maxCommandError + logger.RelayBufferSize() - logger.MaxRelayLineBytes

	o.tail = append(o.tail, data...)
	o.tail = append(o.tail[:0], o.tail[max(0, len(o.tail)-limit):]...)

	if _, err := o.next.Write(data); err != nil {
		return 0, fmt.Errorf("pass errors on: %w", err)
	}

	return len(data), nil
}

func (o *commandErrors) finish() string {
	text, dropped := logger.RedactTail(string(o.tail), maxCommandError)
	text = strings.TrimSpace(text)
	line := text[strings.LastIndexByte(text, '\n')+1:]

	// An incomplete first line says nothing reliable about the failure.
	if dropped > 0 && line == text {
		return ""
	}

	return line
}
