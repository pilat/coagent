package pipeline

import (
	"fmt"
	"unicode/utf8"

	"github.com/pilat/coagent/internal/controllerapi"
)

const (
	maxProblems = 100
	// Keep the longest ordinary cycle explanation whole without unbounded answers.
	maxProblemTextBytes = 2000
)

func (v *validator) report(block, format string, args ...any) {
	v.addProblem(block, "", format, args...)
}

func (v *validator) reportConnection(connection controllerapi.Connection, format string, args ...any) {
	v.addProblem(connection.From, connection.To, format, args...)
}

func (v *validator) addProblem(block, connectionTo, format string, args ...any) {
	if len(v.problems) == maxProblems {
		v.problems[maxProblems-1] = controllerapi.PipelineProblem{
			Text: "There are more problems; fix these and save the pipeline again.",
		}

		return
	}

	v.problems = append(v.problems, controllerapi.PipelineProblem{
		Block:        problemText(block),
		ConnectionTo: problemText(connectionTo),
		Text:         problemText(fmt.Sprintf(format, args...)),
	})
}

func problemText(text string) string {
	if len(text) <= maxProblemTextBytes {
		return text
	}

	end := maxProblemTextBytes
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}

	return text[:end] + "…"
}
