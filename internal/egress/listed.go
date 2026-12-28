package egress

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
)

const httpsPort = "443"

type listedKey struct{}

// listedTunnel is a tunnel whose TLS ends here, because its host has a secret.
type listedTunnel struct {
	*clientConn
	host string
}

// isListed leaves other ports of a listed host, and other spellings of its name, unopened and without a key.
func (p *Proxy) isListed(host, port string) bool {
	_, listed := p.listed[strings.ToLower(host)]

	return listed && port == httpsPort
}

// endTLS leaves the tunnel to the HTTPS server, which closes it.
func (p *Proxy) endTLS(w http.ResponseWriter, r *http.Request, host string) {
	client, err := hijack(w)
	if err != nil {
		logger.Ctx(r.Context()).Named("egress.tunnel").Debug("handoff_failed", zap.Error(err))

		return
	}

	p.tunnels.give(tls.Server(&listedTunnel{clientConn: client, host: strings.ToLower(host)}, &tls.Config{
		Certificates: []tls.Certificate{p.authority.leaf},
		MinVersion:   tls.VersionTLS12,
	}))
}

func withListedTunnel(ctx context.Context, conn net.Conn) context.Context {
	if secured, ok := conn.(*tls.Conn); ok {
		if tunnel, ok := secured.NetConn().(*listedTunnel); ok {
			ctx = context.WithValue(tunnel.context(ctx), clientConnKey{}, tunnel.clientConn)

			return context.WithValue(ctx, listedKey{}, tunnel)
		}
	}

	return ctx
}

// serveListed refuses a request for another host than the tunnel's, or the key would go where it is not listed.
func (p *Proxy) serveListed(w http.ResponseWriter, r *http.Request) {
	tunnel, ok := r.Context().Value(listedKey{}).(*listedTunnel)
	host := strings.TrimSuffix(strings.ToLower(r.Host), ":"+httpsPort)

	if !ok || host != tunnel.host || r.URL.IsAbs() || r.URL.Host != "" || r.Method == http.MethodConnect {
		http.Error(w, "coagent: the request names another host than its tunnel", http.StatusMisdirectedRequest)

		return
	}

	// The answer to a TRACE is the request as the host received it, with the real key.
	if strings.EqualFold(r.Method, http.MethodTrace) {
		http.Error(w, "coagent: no TRACE to a host that has a secret", http.StatusMethodNotAllowed)

		return
	}

	p.exchange.ServeHTTP(w, r)
}

func (p *Proxy) serveTunnels() {
	log := logger.Named("egress.tunnels")

	defer func() {
		if value := recover(); value != nil {
			log.Error("listed_hosts_panic", zap.Any("panic", value), zap.Stack("stack"))
		}
	}()

	if err := p.https.Serve(p.tunnels); err != nil && err != http.ErrServerClosed {
		log.Error("serve_listed_hosts", zap.Error(err))
	}
}

func exchangeRequest(request *httputil.ProxyRequest) {
	tunnel, ok := request.In.Context().Value(listedKey{}).(*listedTunnel)
	if !ok {
		return
	}

	keepQuery(request)

	request.Out.URL.Scheme = "https"
	request.Out.URL.Host = tunnel.host
	request.Out.Host = tunnel.host
	exchangeKeys(request.Out.Header, tunnel.tree.replacers[tunnel.host])
}
