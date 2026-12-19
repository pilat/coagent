package session

import (
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (s *Session) emitInputRelease(c sessionwire.Commit) {
	releasesInput := c.ClosesRun

	for _, outputs := range [][]sessionwire.Output{c.Outputs, c.Unfired.Outputs} {
		for _, output := range outputs {
			if output.ReleasesInput {
				releasesInput = true
				break
			}
		}
	}

	if releasesInput {
		s.emit(sessionevent.Notification{
			Type:       sessionevent.NotifyModelWorking,
			Attributes: map[string]any{workingAttribute: false},
		})
	}
}

func (s *Session) liveOutputs(c sessionwire.Commit, result *sessionwire.CommitResult) []*sessionwire.OutputCommit {
	outputs := append([]sessionwire.Output{}, c.Outputs...)
	if !result.BudgetFired {
		outputs = append(outputs, c.Unfired.Outputs...)
	}

	if s.outputEnabled || len(result.Outputs) > 0 {
		live := make([]*sessionwire.OutputCommit, 0, len(result.Outputs))
		for _, output := range result.Outputs {
			if !output.PersistOnly {
				live = append(live, output)
			}
		}

		return live
	}

	live := make([]*sessionwire.OutputCommit, 0, len(outputs))
	for _, output := range outputs {
		if !output.PersistOnly {
			live = append(live, &sessionwire.OutputCommit{LiveContent: output.Content})
		}
	}

	return live
}

func (s *Session) emitCommitted(outputs []*sessionwire.OutputCommit, fired bool) {
	if fired {
		s.emit(
			sessionevent.Notification{
				Type:       sessionevent.NotifyModelWorking,
				Attributes: map[string]any{workingAttribute: false},
			},
		)
	}

	for _, output := range outputs {
		if output != nil && !output.Existing {
			content := output.LiveContent
			if content == "" {
				content = output.Content
			}

			if content != "" {
				s.emit(sessionevent.Notification{
					Type:    sessionevent.NotifyMessage,
					Message: content,
				})
			}
		}
	}
}
