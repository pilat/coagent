package egress

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httputil"
	"slices"
	"strconv"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/boxssh"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/netguard"
)

const (
	dialTimeout       = 30 * time.Second
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
	maxHeaderBytes    = 128 << 10
)

type dialFunc func(ctx context.Context, network, address string) (net.Conn, error)

type clientConnKey struct{}

// Proxy carries the traffic of admitted trees to public hosts. Bodies stream through and have no time limit.
type Proxy struct {
	http      *http.Server
	clients   *handoff
	forward   *httputil.ReverseProxy
	transport *http.Transport
	https     *http.Server
	tunnels   *handoff
	exchange  *httputil.ReverseProxy
	secrets   []Secret
	listed    map[string]struct{}
	authority *authority
	identity  Identity
	ssh       *boxssh.Server
	dial      dialFunc
	mu        sync.Mutex
	trees     map[[32]byte]*tree
}

// New admits nothing until Open and ends TLS only for the hosts of secrets.
func New(secrets []Secret, identity Identity, ssh *boxssh.Server) (*Proxy, error) {
	listed := listedHosts(secrets)

	authority, err := newAuthority(slices.Sorted(maps.Keys(listed)))
	if err != nil {
		return nil, err
	}

	dialer := &net.Dialer{Timeout: dialTimeout, ControlContext: netguard.Check(refusePrivate)}

	p := &Proxy{
		clients:   newHandoff(),
		tunnels:   newHandoff(),
		secrets:   secrets,
		listed:    listed,
		authority: authority,
		identity:  identity,
		ssh:       ssh,
		dial:      dialer.DialContext,
		trees:     make(map[[32]byte]*tree),
	}
	p.http = newServer(p)
	p.transport = &http.Transport{
		// Transport detaches request cancellation but retains the admitted connection.
		// The connection watcher must also end when the dial returns.
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()

			if client, ok := ctx.Value(clientConnKey{}).(*clientConn); ok {
				ctx = client.context(ctx)
			}

			return p.dial(ctx, network, address)
		},
		DisableCompression:     true,
		IdleConnTimeout:        idleTimeout,
		MaxIdleConns:           maxTreeConnections,
		MaxResponseHeaderBytes: maxHeaderBytes,
		TLSHandshakeTimeout:    readHeaderTimeout,
	}
	p.forward = newForwarder(p.transport, keepQuery)
	p.https = newServer(http.HandlerFunc(p.serveListed))
	p.https.ConnContext = withListedTunnel
	p.exchange = newForwarder(p.transport, exchangeRequest)

	return p, nil
}

// Serve accepts the relays of boxes until Close.
func (p *Proxy) Serve(socket net.Listener) error {
	defer socket.Close()

	go netguard.ServeConns(socket, logger.Named("egress.admission"), p.admit)
	go p.serveTunnels()

	if err := p.http.Serve(p.clients); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve the egress socket: %w", err)
	}

	return nil
}

// Close revokes admissions and closes the socket, tunnels and idle upstreams.
func (p *Proxy) Close() error {
	p.mu.Lock()
	trees := p.trees
	p.trees = nil
	p.mu.Unlock()

	for _, tree := range trees {
		tree.end()
	}

	p.transport.CloseIdleConnections()

	if err := errors.Join(p.http.Close(), p.https.Close()); err != nil {
		return fmt.Errorf("close the egress socket: %w", err)
	}

	return nil
}

// ServeHTTP tunnels a CONNECT, opens an ssh:// name and forwards a plain request. Redirects go back to the client.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.User != nil || r.URL.Host == "" || !validPort(r) {
		http.Error(w, "coagent: invalid proxy target", http.StatusBadRequest)

		return
	}

	switch {
	case r.Method == http.MethodConnect:
		p.tunnel(w, r)
	case r.URL.Scheme == "http":
		p.forward.ServeHTTP(w, r)
	case r.Method == http.MethodGet && r.URL.Scheme == "ssh" && p.ssh != nil:
		p.openSSH(w, r)
	default:
		http.Error(w, "coagent: this proxy takes http:// requests and tunnels", http.StatusBadRequest)
	}
}

func newServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:                      handler,
		DisableGeneralOptionsHandler: true,
		ReadHeaderTimeout:            readHeaderTimeout,
		MaxHeaderBytes:               maxHeaderBytes,
		IdleTimeout:                  idleTimeout,
		ErrorLog:                     zap.NewStdLog(logger.Named("egress.http")),
		ConnContext: func(ctx context.Context, conn net.Conn) context.Context {
			if client, ok := conn.(*clientConn); ok {
				return context.WithValue(client.context(ctx), clientConnKey{}, client)
			}

			return ctx
		},
	}
}

func newForwarder(transport http.RoundTripper, rewrite func(*httputil.ProxyRequest)) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite:       rewrite,
		Transport:     transport,
		FlushInterval: -1,
		ErrorLog:      zap.NewStdLog(logger.Named("egress.http")),
		ErrorHandler:  refuse,
	}
}

// keepQuery undoes the cleaning that ReverseProxy gives a query it cannot parse; the host gets what the client sent.
func keepQuery(request *httputil.ProxyRequest) {
	request.Out.URL.RawQuery = request.In.URL.RawQuery
}

func validPort(r *http.Request) bool {
	port := r.URL.Port()
	if port == "" {
		return r.Method != http.MethodConnect
	}

	n, err := strconv.Atoi(port)

	return err == nil && n > 0 && n <= 65535
}

// refuse tells a box why a private address failed; other causes may describe the server's network.
func refuse(w http.ResponseWriter, r *http.Request, err error) {
	logger.Ctx(r.Context()).Named("egress.proxy").Debug("request_failed", zap.String("host", r.Host), zap.Error(err))

	if _, ok := errors.AsType[*refusedError](err); ok {
		reason := "coagent: " + r.Host + " does not lead to a public address, and a box reaches only public hosts"
		http.Error(w, reason, http.StatusForbidden)

		return
	}

	http.Error(w, "coagent: cannot reach "+r.Host, http.StatusBadGateway)
}
