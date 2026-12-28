package egress

import "net"

// handoff is a listener for connections that something else has already accepted.
type handoff struct {
	conns  chan net.Conn
	closed chan struct{}
}

func newHandoff() *handoff {
	return &handoff{
		conns:  make(chan net.Conn),
		closed: make(chan struct{}),
	}
}

func (h *handoff) Accept() (net.Conn, error) {
	select {
	case conn := <-h.conns:
		return conn, nil
	case <-h.closed:
		return nil, net.ErrClosed
	}
}

func (h *handoff) Close() error {
	close(h.closed)

	return nil
}

func (*handoff) Addr() net.Addr { return &net.UnixAddr{Net: "unix"} }

// give passes conn on, or closes it when nobody serves any more.
func (h *handoff) give(conn net.Conn) {
	select {
	case h.conns <- conn:
	case <-h.closed:
		_ = conn.Close()
	}
}
