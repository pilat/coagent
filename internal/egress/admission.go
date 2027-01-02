package egress

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

const (
	treeTokenLength = 64
	// Each connection costs the server two descriptors, and one tree must not use them up.
	maxTreeConnections = 256
)

type tree struct {
	holder    []zap.Field
	replacers map[string]*strings.Replacer
	mu        sync.Mutex
	conns     map[*clientConn]struct{} // Nil once the agent has ended.
}

type clientConn struct {
	*net.UnixConn
	tree      *tree
	closed    chan struct{}
	closeOnce sync.Once
}

// Open admits connections that begin with token, until End. The holder says in the server's log whose they are.
func (p *Proxy) Open(token string, virtualKeys map[string]string, holder ...zap.Field) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.trees == nil {
		return
	}

	p.trees[sha256.Sum256([]byte(token))] = &tree{
		holder:    holder,
		replacers: p.replacers(virtualKeys),
		conns:     make(map[*clientConn]struct{}),
	}
}

// End closes everything the token's agent still has open.
func (p *Proxy) End(token string) {
	hash := sha256.Sum256([]byte(token))

	p.mu.Lock()
	ended := p.trees[hash]
	delete(p.trees, hash)
	p.mu.Unlock()

	if ended != nil {
		ended.end()
	}
}

// admit reads the token before any HTTP, so that net/http sees only connections of a living tree.
func (p *Proxy) admit(conn net.Conn) error {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		_ = conn.Close()
		return errors.New("the egress socket is not a unix socket")
	}

	admitting, err := p.identify(unixConn)
	if err != nil {
		_ = unixConn.Close()
		return err
	}

	client := &clientConn{
		UnixConn: unixConn,
		tree:     admitting,
		closed:   make(chan struct{}),
	}
	if err := admitting.add(client); err != nil {
		_ = client.Close()
		return err
	}

	p.clients.give(client)

	return nil
}

func (p *Proxy) identify(conn *net.UnixConn) (*tree, error) {
	if err := conn.SetReadDeadline(time.Now().Add(readHeaderTimeout)); err != nil {
		return nil, fmt.Errorf("limit the wait for a tree token: %w", err)
	}

	token := make([]byte, treeTokenLength)
	if _, err := io.ReadFull(conn, token); err != nil {
		return nil, fmt.Errorf("read the tree token: %w", err)
	}

	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		return nil, fmt.Errorf("lift the limit of a tree token: %w", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	admitting := p.trees[sha256.Sum256(token)]
	if admitting == nil {
		return nil, errors.New("the tree token is not valid")
	}

	return admitting, nil
}

func (c *clientConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	c.tree.remove(c)

	if err := c.UnixConn.Close(); err != nil {
		return fmt.Errorf("close a box's connection: %w", err)
	}

	return nil
}

func (c *clientConn) context(parent context.Context) context.Context {
	ctx, cancel := context.WithCancel(parent)

	go func() {
		defer cancel()

		select {
		case <-c.closed:
		case <-ctx.Done():
		}
	}()

	return ctx
}

func (t *tree) add(conn *clientConn) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.conns == nil {
		return errors.New("the agent has ended")
	}

	if len(t.conns) == maxTreeConnections {
		return errors.New("the tree has too many open connections")
	}

	t.conns[conn] = struct{}{}

	return nil
}

func (t *tree) remove(conn *clientConn) {
	t.mu.Lock()
	defer t.mu.Unlock()

	delete(t.conns, conn)
}

func (t *tree) end() {
	t.mu.Lock()
	open := t.conns
	t.conns = nil
	t.mu.Unlock()

	for conn := range open {
		_ = conn.Close()
	}
}
