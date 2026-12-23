package agentclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/internal/sessionwire"
)

type remoteError struct {
	message string
	cause   error
}

func (e remoteError) Error() string { return e.message }
func (e remoteError) Unwrap() error { return e.cause }

func restoreError(err error) error {
	if err == nil {
		return nil
	}

	remote, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return err
	}

	var cause error

	switch {
	case remote.Code() == connect.CodeNotFound:
		cause = sessionwire.ErrProcessNotFound
	case remote.Code() == connect.CodeAborted:
		cause = sessionwire.ErrInputResolved
	case remote.Code() == connect.CodeCanceled && (remote.IsRemote() || errors.Is(remote, context.Canceled)):
		cause = context.Canceled
	case remote.Code() == connect.CodeDeadlineExceeded:
		cause = context.DeadlineExceeded
	}

	return remoteError{message: remote.Message(), cause: cause}
}

func decode[T any](data []byte) (T, error) {
	var value T

	if err := json.Unmarshal(data, &value); err != nil {
		return value, fmt.Errorf("decode agent response: %w", err)
	}

	return value, nil
}
