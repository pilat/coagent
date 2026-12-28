package egress

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/netguard"
)

const established = "HTTP/1.1 200 Connection established\r\n\r\n"

// Unlisted tunnels preserve the peer's protocol and certificate.
func (p *Proxy) tunnel(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength != 0 || len(r.TransferEncoding) != 0 || r.URL.Scheme != "" ||
		r.URL.Path != "" || r.URL.RawQuery != "" {
		http.Error(w, "coagent: a tunnel request requires only a host and port", http.StatusBadRequest)

		return
	}

	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		http.Error(w, "coagent: a tunnel needs a host and a port", http.StatusBadRequest)

		return
	}

	if p.isListed(host, port) {
		p.endTLS(w, r, host)

		return
	}

	conn, err := p.dial(r.Context(), "tcp", r.Host)
	if err != nil {
		refuse(w, r, err)
		return
	}

	upstream, ok := conn.(netguard.Stream)
	if !ok {
		_ = conn.Close()

		refuse(w, r, errors.New("the host's connection is not a stream"))

		return
	}

	var client netguard.Stream

	client, err = hijack(w)
	if err != nil {
		_ = upstream.Close()

		logger.Ctx(r.Context()).Named("egress.tunnel").Debug("handoff_failed", zap.Error(err))

		return
	}

	stop := context.AfterFunc(r.Context(), func() { _ = upstream.Close() })
	defer stop()

	netguard.Join(client, upstream)
}

// hijack answers the tunnel request. A client has to wait for that answer before it sends anything more.
func hijack(w http.ResponseWriter) (*clientConn, error) {
	conn, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return nil, fmt.Errorf("take over the connection: %w", err)
	}

	client, ok := conn.(*clientConn)
	if !ok || buffered.Reader.Buffered() > 0 {
		_ = conn.Close()
		return nil, errors.New("the client did not wait for its tunnel")
	}

	if _, err := io.WriteString(client, established); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("answer the tunnel request: %w", err)
	}

	return client, nil
}
