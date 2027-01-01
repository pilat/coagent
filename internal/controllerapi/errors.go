package controllerapi

import (
	"errors"
	"fmt"
)

// ErrUnavailable lets clients retry a read that received no answer from its agent.
var ErrUnavailable = errors.New("the session's files are unavailable right now; try again")

// ErrDockerUnavailable lets clients retry a read that Docker did not answer.
var ErrDockerUnavailable = errors.New("docker cannot be used right now")

// ErrConfigurationUnreadable lets clients read again once the operator has corrected the file.
var ErrConfigurationUnreadable = errors.New("the configuration cannot be shown right now")

// ErrConfigurationChanged refuses a change that was made for an earlier file.
var ErrConfigurationChanged = errors.New("the configuration was changed by somebody else")

// ErrWorktreeCreation refuses creation requests retained by earlier clients.
// Each caller adds what its reader can do instead.
var ErrWorktreeCreation = errors.New("coagent no longer creates worktrees")

// ErrNoPipeline answers for a pipeline that never existed or was removed.
var ErrNoPipeline = errors.New("this pipeline does not exist")

// ErrPipelineChanged refuses a save that would overwrite a change made since the document was opened.
var ErrPipelineChanged = errors.New(
	"the pipeline was changed after you opened it; load it again and repeat your change",
)

// ErrNoBlockOutput answers for an unknown execution, an AI block or an execution outside an app's projects.
var ErrNoBlockOutput = errors.New("this execution of a block does not exist or has no output of its own")

// OperatorRefusalError rejects an authenticated caller that holds no operator authority.
type OperatorRefusalError string

// Error returns the refusal without adding an internal prefix.
func (e OperatorRefusalError) Error() string { return string(e) }

// ProjectChatWriteRefusal is the refusal shown when an app targets a project's chat.
func ProjectChatWriteRefusal(id int64) error {
	return OperatorRefusalError(fmt.Sprintf("session #%d is the project's chat; an app cannot send to it", id))
}
