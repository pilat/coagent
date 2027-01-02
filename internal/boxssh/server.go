package boxssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/crypto/ssh"

	"github.com/pilat/coagent/internal/logger"
)

const (
	handshakeTimeout = 10 * time.Second
	// Every session is a buffer and a process of the server's, whose memory limit covers them all.
	maxSessions = 64
)

// Server ends the SSH connections of boxes and carries their sessions on with the machine's own ssh.
type Server struct {
	accounts map[string]account
	hostKey  ssh.Signer
	slots    chan struct{}
	mu       sync.Mutex
	closed   bool
	running  sync.WaitGroup
}

// New asks the machine's ssh what each name means. A name it cannot explain is logged and left out.
func New(ctx context.Context, names []string) (*Server, error) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate the host key for boxes: %w", err)
	}

	hostKey, err := ssh.NewSignerFromKey(private)
	if err != nil {
		return nil, fmt.Errorf("prepare the host key for boxes: %w", err)
	}

	accounts := make(map[string]account, len(names))

	for _, name := range names {
		resolved, err := resolveAccount(ctx, name)
		if err != nil {
			logger.Ctx(ctx).Named("boxssh.server").Warn("name_left_out", zap.String("name", name), zap.Error(err))

			continue
		}

		accounts[name] = resolved
	}

	return &Server{
		accounts: accounts,
		hostKey:  hostKey,
		slots:    make(chan struct{}, maxSessions),
	}, nil
}

// Check says why a box cannot open name on port; the text is for the box.
func (s *Server) Check(name, port string) error {
	known, ok := s.accounts[name]
	if !ok {
		return fmt.Errorf("%s is not a name that boxes may use with ssh; the operator lists them in box.ssh", name)
	}

	if port != known.port {
		return fmt.Errorf("%s has port %s in the ssh settings of coagent's machine, not %s", name, known.port, port)
	}

	return nil
}

// Serve returns when the connection has ended and nothing it started runs any more. Cancelling ctx ends it.
func (s *Server) Serve(ctx context.Context, conn net.Conn, name string) {
	defer conn.Close()

	if !s.begin() {
		return
	}
	defer s.running.Done()

	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	log := logger.Ctx(ctx).Named("boxssh.server").With(zap.String("name", name))

	client, channels, requests, err := s.handshake(conn, name)
	if err != nil {
		log.Debug("handshake_failed", zap.Error(err))

		return
	}
	defer client.Close()

	log.Info("opened")

	// Forwarding is asked for here; every request is answered with a refusal.
	go ssh.DiscardRequests(requests)

	s.serveChannels(ctx, name, channels)
}

// Close refuses new connections and waits, as long as ctx allows, for existing ones to end.
func (s *Server) Close(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()

	ended := make(chan struct{})

	go func() {
		s.running.Wait()
		close(ended)
	}()

	select {
	case <-ended:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for the ssh connections of boxes: %w", ctx.Err())
	}
}

func (s *Server) begin() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return false
	}

	s.running.Add(1)

	return true
}

func (s *Server) serveChannels(ctx context.Context, name string, channels <-chan ssh.NewChannel) {
	target := s.accounts[name]

	var sessions sync.WaitGroup

	for offered := range channels {
		if offered.ChannelType() != "session" {
			_ = offered.Reject(ssh.Prohibited, "coagent carries commands, shells and sftp, and forwards nothing")

			continue
		}

		select {
		case s.slots <- struct{}{}:
		default:
			_ = offered.Reject(ssh.ResourceShortage, "coagent: too many ssh sessions are open")

			continue
		}

		sessions.Go(func() {
			defer func() { <-s.slots }()

			serveSession(ctx, name, target, offered)
		})
	}

	sessions.Wait()
}

func (s *Server) handshake(
	conn net.Conn,
	name string,
) (*ssh.ServerConn, <-chan ssh.NewChannel, <-chan *ssh.Request, error) {
	if err := conn.SetDeadline(time.Now().Add(handshakeTimeout)); err != nil {
		return nil, nil, nil, fmt.Errorf("limit the handshake: %w", err)
	}

	config := &ssh.ServerConfig{
		ServerVersion: "SSH-2.0-coagent",
		// The connection was opened with a living tree's token, so the box has nothing left to prove.
		NoClientAuth:         true,
		NoClientAuthCallback: s.accounts[name].admit,
	}
	config.AddHostKey(s.hostKey)

	client, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("answer the box's ssh: %w", err)
	}

	if err := conn.SetDeadline(time.Time{}); err != nil {
		return nil, nil, nil, errors.Join(fmt.Errorf("lift the limit of the handshake: %w", err), client.Close())
	}

	return client, channels, requests, nil
}
