package controllerapi

import "errors"

// ErrUnavailable lets clients retry a read that received no answer from its agent.
var ErrUnavailable = errors.New("the session's files are unavailable right now; try again")

// ErrWorktreeCreation refuses creation requests retained by earlier clients.
var ErrWorktreeCreation = errors.New(
	"coagent no longer creates worktrees; create one with git and start a session in its folder",
)
