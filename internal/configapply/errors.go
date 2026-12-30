package configapply

import (
	"errors"
)

const invalidSecretsText = "the secrets file is not valid (dotenv syntax); correct it on the server"

var (
	// ErrStale refuses a change that was made for an earlier file.
	ErrStale   = errors.New("config.yaml has changed since it was read; check the values and try again")
	errClaimed = errors.New("another config change is already being applied — make one change at a time")
	errApplied = errors.New("the server already runs with this configuration")
	errNoCopy  = errors.New("the server has no copy of the configuration it uses; edit config.yaml on the server")
)
