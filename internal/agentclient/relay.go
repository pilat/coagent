package agentclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/netguard"
)

// Relay is the loopback proxy address of one tree's programs, which know neither the token nor the socket.
type Relay struct {
	listener net.Listener
	socket   string
	token    string
}

// NewRelay binds the address that the box's proxy variables already name.
func NewRelay(ctx context.Context, address, socketPath, token string) (*Relay, error) {
	var config net.ListenConfig

	listener, err := config.Listen(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("bind the box's way to the network: %w", err)
	}

	return &Relay{listener: listener, socket: socketPath, token: token}, nil
}

// Serve carries connections until Close; the ones still open end with the agent's process.
func (r *Relay) Serve() {
	netguard.ServeConns(r.listener, logger.Named("agentclient.relay"), r.carry)
}

// Close frees the address.
func (r *Relay) Close() error {
	if err := r.listener.Close(); err != nil {
		return fmt.Errorf("close the box's way to the network: %w", err)
	}

	return nil
}

func (r *Relay) carry(conn net.Conn) error {
	client, ok := conn.(netguard.Stream)
	if !ok {
		_ = conn.Close()
		return errors.New("the client's connection is not a stream")
	}

	server, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: r.socket, Net: "unix"})
	if err != nil {
		_ = client.Close()
		return fmt.Errorf("dial the egress socket: %w", err)
	}

	if _, err := io.WriteString(server, r.token); err != nil {
		_ = client.Close()
		_ = server.Close()

		return fmt.Errorf("send the tree token: %w", err)
	}

	netguard.Join(client, server)

	return nil
}
