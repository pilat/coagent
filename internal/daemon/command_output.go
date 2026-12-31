package daemon

import (
	"bytes"
	"io"
	"sync"

	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipelinestore"
)

const logBytes = 256 * 1024

// tail keeps the end of a stream and counts all of it.
type tail struct {
	size    int
	data    []byte
	written int64
}

// commandOutput holds the end of each stream and of both in the order they arrived.
type commandOutput struct {
	mu     sync.Mutex
	out    tail
	errors tail
	log    tail
	saved  int64
}

type commandStream struct {
	output *commandOutput
	tail   *tail
}

func newCommandOutput() *commandOutput {
	return &commandOutput{
		out:    tail{size: pipelinestore.HandedOnBytes + pipelinestore.OutputMargin()},
		errors: tail{size: pipelinestore.HandedOnBytes + pipelinestore.OutputMargin()},
		log:    tail{size: logBytes + pipelinestore.OutputMargin()},
	}
}

func (o *commandOutput) stdout() io.Writer { return commandStream{output: o, tail: &o.out} }
func (o *commandOutput) stderr() io.Writer { return commandStream{output: o, tail: &o.errors} }

// Write never fails, so a program is not disturbed by how much of its output is kept.
func (s commandStream) Write(data []byte) (int, error) {
	s.output.mu.Lock()
	defer s.output.mu.Unlock()

	s.tail.add(data)
	s.output.log.add(data)

	return len(data), nil
}

// handedOn returns raw stream tails and whether their beginnings are missing.
func (o *commandOutput) handedOn() pipeline.Output {
	o.mu.Lock()
	defer o.mu.Unlock()

	return pipeline.Output{
		Text:      string(o.out.end()),
		TextCut:   o.out.written > int64(len(o.out.end())),
		Errors:    string(o.errors.end()),
		ErrorsCut: o.errors.written > int64(len(o.errors.end())),
	}
}

// takeLog returns the log when it has grown since the last call. It is masked when it is read.
func (o *commandOutput) takeLog() ([]byte, int64, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.log.written == o.saved {
		return nil, 0, false
	}

	o.saved = o.log.written

	return bytes.Clone(o.log.end()), o.log.written, true
}

func (t *tail) add(data []byte) {
	t.written += int64(len(data))
	t.data = append(t.data, data...)

	// Trimming at twice the size moves each byte once on average.
	if len(t.data) > 2*t.size {
		t.data = append(t.data[:0], t.end()...)
	}
}

func (t *tail) end() []byte { return t.data[max(0, len(t.data)-t.size):] }
