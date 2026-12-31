package environment

import (
	"bytes"
	"fmt"

	"github.com/pilat/coagent/internal/logger"
)

type agentOutput struct {
	source  string
	token   string
	pending []byte
	limit   int
	last    string
}

func newAgentOutput(projectID int64, token string) *agentOutput {
	return &agentOutput{
		source: fmt.Sprintf("agent of project %d", projectID),
		token:  token,
		limit:  logger.RelayBufferSize(token),
	}
}

func (o *agentOutput) Write(data []byte) (int, error) {
	written := len(data)
	for len(data) != 0 {
		line, rest, complete := bytes.Cut(data, []byte{'\n'})
		o.pending = append(o.pending, line[:min(len(line), o.limit-len(o.pending))]...)

		if !complete {
			break
		}

		o.flush()

		data = rest
	}

	return written, nil
}

func (o *agentOutput) finish() string {
	if len(o.pending) != 0 {
		o.flush()
	}

	return o.last
}

func (o *agentOutput) flush() {
	o.last = logger.Relay(o.source, string(o.pending), o.token)
	o.pending = o.pending[:0]
}
