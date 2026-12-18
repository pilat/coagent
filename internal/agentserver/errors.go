package agentserver

import (
	"context"
	"encoding/json"
	"errors"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/internal/sessionwire"
)

func storeError(err error) error {
	if err == nil {
		return nil
	}

	code := connect.CodeUnknown

	switch {
	case errors.Is(err, sessionwire.ErrInputResolved):
		code = connect.CodeAborted
	case errors.Is(err, context.Canceled):
		code = connect.CodeCanceled
	case errors.Is(err, context.DeadlineExceeded):
		code = connect.CodeDeadlineExceeded
	}

	return connect.Errorf(code, "%s", err.Error())
}

func encode(value any, err error) ([]byte, error) {
	if err != nil {
		return nil, storeError(err)
	}

	data, err := json.Marshal(value)

	return data, storeError(err)
}
