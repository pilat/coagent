package agentserver

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
)

// Serve accepts agents until Close releases the listener and its connections.
func (s *Server) Serve(listener net.Listener) error {
	err := s.http.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("serve session agents: %w", err)
	}

	return nil
}

// Close runs after agents have released their final reports and process records.
func (s *Server) Close() error {
	if err := s.http.Close(); err != nil {
		return fmt.Errorf("close agent socket: %w", err)
	}

	return nil
}

func newAgentHTTPServer(server *connect.Server) *http.Server {
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server,
		connecthttp.WithReadMaxBytes(llmwire.MaxModelRequestBytes),
		connecthttp.WithCompressors(),
	)

	return &http.Server{
		ErrorLog:                     zap.NewStdLog(logger.Named("agentserver.http")),
		DisableGeneralOptionsHandler: true,
		Handler:                      mux,
		ReadHeaderTimeout:            10 * time.Second,
		IdleTimeout:                  2 * time.Minute,
	}
}
