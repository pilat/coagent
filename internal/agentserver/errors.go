package agentserver

import (
	"context"
	"encoding/json"
	"errors"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

var (
	// ErrNoAnswer keeps interrupted reads distinct from a permanent refusal.
	ErrNoAnswer = errors.New("the session's agent did not answer")
	// ErrFileMissing restores a missing file without matching an agent's error text.
	ErrFileMissing = errors.New("the requested file is missing")
	errAgentEnded  = errors.New("the agent has ended")
)

func callError(err error) error {
	if err == nil {
		return nil
	}

	code := connect.CodeUnknown

	switch {
	case errors.Is(err, sessionwire.ErrProcessNotFound):
		code = connect.CodeNotFound
	case errors.Is(err, sessionwire.ErrInputResolved):
		code = connect.CodeAborted
	case errors.Is(err, context.Canceled):
		code = connect.CodeCanceled
	case errors.Is(err, context.DeadlineExceeded):
		code = connect.CodeDeadlineExceeded
	}

	return connect.Errorf(code, "%s", err.Error())
}

func maskedCallError(err error) error {
	return connect.Errorf(connect.CodeOf(callError(err)), "%s", logger.Redact(err.Error()))
}

func encode(value any, err error) ([]byte, error) {
	if err != nil {
		return nil, callError(err)
	}

	data, err := json.Marshal(value)

	return data, callError(err)
}
