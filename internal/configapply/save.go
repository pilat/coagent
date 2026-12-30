package configapply

import (
	"context"
	"errors"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configops"
)

// Save writes one change to the file it was made for and leaves the running server as it is.
func (a *Service) Save(ctx context.Context, revision string, change Change) (string, error) {
	if err := a.claim(); err != nil {
		return "", err
	}
	defer a.release()

	return a.save(ctx, revision, func(document []byte) ([]byte, error) {
		if _, err := a.valid(document); err != nil {
			return nil, err
		}

		return change.edit(document)
	})
}

// Discard returns the file to the exact text the server started with, so hand edits since then go as well.
func (a *Service) Discard(ctx context.Context, revision string) (string, error) {
	if err := a.claim(); err != nil {
		return "", err
	}
	defer a.release()

	booted := a.bootedDocument()

	return a.save(ctx, revision, func([]byte) ([]byte, error) {
		if booted == nil {
			return nil, errNoCopy
		}

		return booted, nil
	})
}

// Apply restarts the server with the file as it was read. The file is committed again, so a failed
// boot has a way back even from a hand edit.
func (a *Service) Apply(ctx context.Context, revision string) error {
	if err := a.claim(); err != nil {
		return err
	}

	unchanged := func(document []byte) ([]byte, error) {
		used := parsedOrNil(a.bootedDocument())
		saved := parsedOrNil(document)

		same := used != nil && saved != nil &&
			len(differences(used, saved, func(name string) string { return name })) == 0
		if a.isBooted(revision) || same {
			return nil, errApplied
		}

		return document, nil
	}
	if _, err := a.commit(ctx, revision, unchanged); err != nil {
		a.release()

		return err
	}

	a.mu.Lock()
	a.rolledBack = false
	a.mu.Unlock()

	// The claim is kept: nothing may be written between here and the restart.
	a.restart <- struct{}{}

	return nil
}

// save forgets the changes a rollback refused: the operator has moved on from them.
func (a *Service) save(ctx context.Context, revision string, edit func([]byte) ([]byte, error)) (string, error) {
	saved, err := a.commit(ctx, revision, edit)
	if err != nil {
		return "", err
	}

	a.mu.Lock()
	a.rolledBack = false
	a.mu.Unlock()

	return saved, nil
}

func (a *Service) commit(ctx context.Context, revision string, edit func([]byte) ([]byte, error)) (string, error) {
	document, _, err := a.read()
	if document != nil && config.RevisionOf(document) != revision {
		return "", ErrStale
	}

	if err != nil {
		if errors.Is(err, config.ErrInvalidSecrets) {
			return "", errors.New(invalidSecretsText)
		}

		return "", UnreadableError(unreadableText)
	}

	candidate, err := edit(document)
	if err != nil {
		if errors.Is(err, errMasked) {
			return "", errMasked
		}

		if errors.Is(err, errApplied) || errors.Is(err, errNoCopy) {
			return "", err
		}

		return "", errors.New(a.maskCurrent(err.Error(), document, candidate))
	}

	staged, verdict := a.ops.StageEdit(candidate)
	if verdict.Failed() {
		return "", errors.New(a.maskCurrent(verdict.Reason(), document, candidate))
	}

	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	if verdict := a.ops.Commit(staged, configops.Pending{}); verdict.Failed() {
		return "", errors.New(a.maskCurrent(verdict.Reason(), document, candidate))
	}

	return staged.Hash, nil
}

func (a *Service) claim() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.claimed {
		return errClaimed
	}

	a.claimed = true

	return nil
}

func (a *Service) release() {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.claimed = false
}
