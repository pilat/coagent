package websearch

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/pilat/coagent/internal/netguard"
)

const requestTimeout = 30 * time.Second

// NewClient refuses link-local and metadata addresses while allowing search servers on the operator's LAN.
func NewClient() *http.Client {
	dialer := &net.Dialer{
		Timeout:        requestTimeout,
		KeepAlive:      requestTimeout,
		ControlContext: netguard.Check(refuseMetadata),
	}

	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		base = &http.Transport{}
	}

	transport := base.Clone()
	transport.DialContext = dialer.DialContext
	// A proxy would connect for us and bypass the address check.
	transport.Proxy = nil

	return &http.Client{Timeout: requestTimeout, Transport: transport}
}

func refuseMetadata(addr netip.Addr) error {
	if netguard.IsMetadata(addr) {
		return fmt.Errorf("destination %s is blocked: link-local or cloud metadata address", addr)
	}

	return nil
}
