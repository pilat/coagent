package daemon

import (
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (a *treeAgents) run(rootID int64, entry, previous *treeAgent, tree sessionwire.Tree) {
	var err error
	log := logger.Named("daemon.agent")

	defer func() {
		if value := recover(); value != nil {
			log.Error("agent_panic", zap.Any("panic", value), zap.Stack("stack"))
			err = fmt.Errorf("supervise session agent: panic: %v", value)
		}

		a.leave(rootID, entry, err)
	}()

	if previous != nil {
		<-previous.vacated
	}

	a.mu.Lock()
	launch := a.byRoot[rootID] == entry
	a.mu.Unlock()

	if !launch {
		return
	}

	log.Debug("launching_agent", zap.Int64("root_id", rootID))

	program := a.environments.StartAgent(tree, entry.token)
	a.mu.Lock()
	entry.process = program
	a.mu.Unlock()

	err = a.supervise(entry.token, program)
	if err == nil {
		err = program.Err()
	}
}

func (a *treeAgents) supervise(token string, program environment.Agent) error {
	overdue := a.server.Overdue(token)
	select {
	case <-program.Started():
		a.server.Launched(token)
	case <-program.Done():
		return nil
	case cause := <-overdue:
		program.Kill()
		<-program.Done()

		return cause
	}

	select {
	case <-program.Done():
		// A completed program must not turn a stop deadline into an unexpected loss.
		select {
		case cause := <-overdue:
			return cause
		default:
			return nil
		}
	case cause := <-overdue:
		program.Kill()
		<-program.Done()

		return cause
	}
}
