package websearch

import (
	"errors"
	"strings"

	"github.com/pilat/coagent/internal/logger"
)

// ErrOff refuses a search independently of the agent's tool registration.
var ErrOff = errors.New("web search is turned off in the configuration")

type maskedError struct {
	text  string
	cause error
}

func (e maskedError) Error() string { return e.text }

func (e maskedError) Unwrap() error { return e.cause }

func (s *Service) maskError(err error) error {
	return maskedError{
		text:  hideSearchKey(err.Error(), s.apiKey),
		cause: err,
	}
}

// excerptResponse bounds a raw error body after masking, so the cut cannot split a secret.
func excerptResponse(body []byte) string {
	const limit = 200

	text := strings.TrimSpace(logger.Redact(string(body)))
	if len(text) > limit {
		return text[:limit]
	}

	return text
}

func hideSearchKey(text, key string) string {
	if key == "" {
		return text
	}

	return strings.ReplaceAll(text, key, "[REDACTED]")
}
