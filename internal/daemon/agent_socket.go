package daemon

import (
	"fmt"
	"net"
)

// ServeAgents serves the private agent protocol until Shutdown closes it.
func (s *Service) ServeAgents(listener net.Listener) error {
	if err := s.agents.server.Serve(listener); err != nil {
		return fmt.Errorf("serve agent socket: %w", err)
	}

	return nil
}
