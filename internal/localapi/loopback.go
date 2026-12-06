package localapi

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Connect mounts every procedure under the proto package.
const apiPathPrefix = "/coagent.v1."

// ListenLoopback refuses addresses other than loopback IP literals before binding.
func ListenLoopback(ctx context.Context, address string) (net.Listener, error) {
	parsed, err := netip.ParseAddrPort(address)
	if err != nil || !parsed.Addr().IsLoopback() || parsed.Addr().Is4In6() {
		return nil, fmt.Errorf("refusing to listen on %q: not a loopback IP address and port", address)
	}

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("listen on loopback %q: %w", address, err)
	}

	return listener, nil
}

// loopbackRoutes sends reads outside the API to the web client; everything else meets the token check.
func loopbackRoutes(webClient, api http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		read := r.Method == http.MethodGet || r.Method == http.MethodHead
		if read && !strings.HasPrefix(r.URL.Path, apiPathPrefix) {
			webClient.ServeHTTP(w, r)
			return
		}

		api.ServeHTTP(w, r)
	})
}
