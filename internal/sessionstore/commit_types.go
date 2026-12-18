package sessionstore

import (
	"errors"
)

var ErrSessionStopping = errors.New("session is stopping")
