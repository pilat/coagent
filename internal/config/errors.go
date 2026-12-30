package config

import "errors"

// ErrInvalidSecrets distinguishes invalid syntax from a file that cannot be read.
var ErrInvalidSecrets = errors.New("not valid dotenv syntax")
