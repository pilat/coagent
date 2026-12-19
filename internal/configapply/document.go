package configapply

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/pilat/coagent/internal/sessionwire"
)

// Read preserves operator formatting and refuses credentials that cannot be hidden whole.
func (a *Service) Read() (string, error) {
	data, err := os.ReadFile(a.ops.ConfigPath())
	if err != nil {
		return "", fmt.Errorf("read current configuration: %w", err)
	}

	document := string(data)
	hidden, _ := a.hide(document)

	if err := checkHiddenCredentials(hidden, document); err != nil {
		return "", err
	}

	return hidden, nil
}

// Edit restores against the current file so a stale placeholder never names another value.
func (a *Service) Edit(ctx context.Context, sessionID int64, document string) (sessionwire.ConfigEdit, error) {
	if document == "" {
		return sessionwire.ConfigEdit{}, errors.New(sessionwire.ConfigDocumentRequiredText())
	}

	data, err := os.ReadFile(a.ops.ConfigPath())
	if err != nil {
		// Commit reports read failures after the candidate has been validated.
		data = nil
	}

	current := string(data)
	_, values := a.hide(current)

	restored, known := restore(document, values)
	if !known {
		return sessionwire.ConfigEdit{
			Refusal: "the document holds a secret placeholder that stands for no current value; read the configuration again with config_read and copy its placeholders unchanged",
		}, nil
	}

	usedPlaceholder := placeholderPattern.MatchString(document)

	staged, verdict := a.ops.StageDocument([]byte(restored))
	if verdict.Failed() {
		return sessionwire.ConfigEdit{Refusal: a.maskRefusal(verdict.Reason(), values, usedPlaceholder)}, nil
	}

	if usedPlaceholder && a.exposesRestoredValue(document, restored) {
		return sessionwire.ConfigEdit{
			Refusal: "a secret placeholder stands where its value would become visible; it belongs only in an api_key or bot_token field on the line of its key; remove it elsewhere",
		}, nil
	}

	result, err := a.apply(ctx, sessionID, staged)
	result.Refusal = a.maskRefusal(result.Refusal, values, usedPlaceholder)

	return result, err
}
