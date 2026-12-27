package agentserver

import (
	"crypto/sha256"
	"errors"
	"time"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

const attachTimeout = 30 * time.Second

// Overdue returns the first reason for which this agent, or the preparation of its box, must be ended.
func (s *Server) Overdue(token string) <-chan error {
	c := s.tokenControl(token)
	if c == nil {
		return nil
	}

	return c.overdue
}

// Launched starts the attach deadline once the agent runs in its box.
func (s *Server) Launched(token string) {
	c := s.tokenControl(token)
	if c == nil {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.launched = true

	if !c.attached && !c.ended {
		c.attachTimer = time.AfterFunc(attachTimeout, func() {
			c.mu.Lock()
			defer c.mu.Unlock()

			if !c.attached && !c.ended {
				c.mark(errAttachOverdue)
			}
		})
	}
}

// Attached reports whether this token's agent established its control stream.
func (s *Server) Attached(token string) bool {
	c := s.tokenControl(token)
	if c == nil {
		return false
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	return c.attached
}

// Shutdown asks an agent to join its runs and processes before leaving.
func (s *Server) Shutdown(token string) {
	c := s.tokenControl(token)
	if c == nil {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.unreachable() {
		c.mark(errNotLaunched)
		return
	}

	if !c.ended {
		c.enqueue(&agentv1.AttachResponse{Message: &agentv1.AttachResponse_Shutdown{Shutdown: &agentv1.Shutdown{}}})
		c.shutdownTimer = c.watch(stopTimeout, ErrStopOverdue, 0)
	}
}

func (s *Server) tokenControl(token string) *control {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.controls[sha256.Sum256([]byte(token))]
}

func (s *Server) loseRuns(commands *control, err error) {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	for id, run := range s.runs {
		if run.control != commands {
			continue
		}

		s.closeRun(id)

		run.err = err
		run.end <- sessionwire.RunEnd{}
	}
}

func (c *control) watch(timeout time.Duration, cause error, requestID uint64) *time.Timer {
	var timer *time.Timer
	timer = time.AfterFunc(timeout, func() {
		c.mu.Lock()
		defer c.mu.Unlock()

		if c.ended || requestID != 0 && c.requests[requestID] == nil {
			return
		}

		if !c.attached {
			timer.Reset(timeout)
			return
		}

		if remaining := timeout - time.Since(c.attachedAt); remaining > 0 {
			timer.Reset(remaining)
			return
		}

		c.mark(cause)
	})

	return timer
}

func (c *control) miss(cause error) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if errors.Is(cause, errDetached) && c.shutdownTimer != nil {
		return false
	}

	if c.attached && !c.ended {
		c.mark(cause)
		return true
	}

	return false
}

// unreachable is true while the box is being prepared.
func (c *control) unreachable() bool {
	return !c.launched && !c.attached && !c.ended
}

func (c *control) mark(cause error) {
	if !c.missed {
		c.missed = true
		c.overdue <- cause
	}
}
