package boxssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/crypto/ssh"

	"github.com/pilat/coagent/internal/logger"
)

const (
	handshakeTimeout = 10 * time.Second
	// Every session is a buffer and a process of the server's, whose memory limit covers them all.
	maxSessions       = 64
	forwardingRefused = "coagent carries commands, shells and sftp, and forwards nothing"
	sessionsExhausted = "coagent: too many ssh sessions are open"
)

// Name is what the machine's ssh settings said about a name of box.ssh when the server started.
type Name struct {
	Name string
	User string
	Port string
	// Problem says why boxes cannot use the name; the user and the port are then empty.
	Problem string
}

// Server ends the SSH connections of boxes and carries their sessions on with the machine's own ssh.
type Server struct {
	names    []Name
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
	learnt := make([]Name, 0, len(names))

	for _, name := range slices.Compact(slices.Sorted(slices.Values(names))) {
		resolved, err := resolveAccount(ctx, name)
		if err != nil {
			logger.Ctx(ctx).Named("boxssh.server").Warn("name_left_out", zap.String("name", name), zap.Error(err))

			learnt = append(learnt, Name{Name: name, Problem: err.Error()})

			continue
		}

		accounts[name] = resolved
		learnt = append(learnt, Name{Name: name, User: resolved.user, Port: resolved.port})
	}

	return &Server{
		names:    learnt,
		accounts: accounts,
		hostKey:  hostKey,
		slots:    make(chan struct{}, maxSessions),
	}, nil
}

// Names returns every name that New was given once, ordered by name, the ones boxes cannot use included.
func (s *Server) Names() []Name {
	return slices.Clone(s.names)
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

// Serve returns once the connection has ended and the ssh processes it started are gone. Cancelling ctx ends it.
func (s *Server) Serve(ctx context.Context, conn net.Conn, name string) {
	defer conn.Close()

	if !s.begin() {
		return
	}
	defer s.running.Done()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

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

	s.serveChannels(ctx, cancel, name, channels)
}

// Close refuses new connections and waits, as long as ctx allows, for existing ones to end.
func (s *Server) Close(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()

	if !runUntilDone(ctx, s.running.Wait) {
		return fmt.Errorf("wait for the ssh connections of boxes: %w", ctx.Err())
	}

	return nil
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

func (s *Server) serveChannels(
	ctx context.Context,
	cancel context.CancelFunc,
	name string,
	channels <-chan ssh.NewChannel,
) {
	var sessions sync.WaitGroup
	defer sessions.Wait()
	defer cancel()

	for ctx.Err() == nil {
		var offered ssh.NewChannel
		select {
		case <-ctx.Done():
			continue
		case offered = <-channels:
		}

		if offered == nil {
			return
		}

		if offered.ChannelType() != "session" {
			runUntilDone(ctx, func() { _ = offered.Reject(ssh.Prohibited, forwardingRefused) })

			continue
		}

		select {
		case s.slots <- struct{}{}:
		default:
			runUntilDone(ctx, func() { _ = offered.Reject(ssh.ResourceShortage, sessionsExhausted) })

			continue
		}

		sessions.Go(func() {
			defer func() { <-s.slots }()

			s.serveSession(ctx, cancel, name, offered)
		})
	}

	go func() {
		for range channels {
		}
	}()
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
