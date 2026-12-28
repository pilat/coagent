package egress

import (
	"fmt"
	"net"
	"net/netip"

	"github.com/pilat/coagent/internal/netguard"
)

var (
	// All public IPv6 addresses lie here; everything else is local, reserved or carries an IPv4 address.
	publicV6 = netip.MustParsePrefix("2000::/3")

	// Not private to net/netip, but never a public host. The comments name what a request would reach.
	specialPrefixes = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"), // Overlay networks and carriers.
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("192.88.99.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("2001::/23"), // Teredo, which carries an IPv4 address, and protocol assignments.
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("2002::/16"), // 6to4, which carries an IPv4 address.
		netip.MustParsePrefix("3fff::/20"),
	}
)

// refusedError distinguishes address policy failures from unreachable hosts.
type refusedError struct {
	addr netip.Addr
}

func (e *refusedError) Error() string {
	return fmt.Sprintf("coagent: %s is not a public address, and a box reaches only public hosts", e.addr)
}

// refusePrivate expects a normalized address and reads the machine's networks each time, because they change.
func refusePrivate(addr netip.Addr) error {
	if !isPublic(addr) {
		return &refusedError{addr: addr}
	}

	networks, err := net.InterfaceAddrs()
	if err != nil {
		return fmt.Errorf("read the server's networks: %w", err)
	}

	return refuseAttached(addr, networks)
}

// refuseAttached covers the machine's public addresses and its neighbours on a public network.
func refuseAttached(addr netip.Addr, networks []net.Addr) error {
	for _, network := range networks {
		prefix, err := netip.ParsePrefix(network.String())
		if err != nil {
			return fmt.Errorf("read the server's network %s: %w", network, err)
		}

		// DHCPv6 assigns /128 addresses; the on-link /64 exists only as a route.
		if prefix.Addr().Is6() && prefix.Addr().IsGlobalUnicast() && prefix.Bits() > 64 {
			prefix = netip.PrefixFrom(prefix.Addr(), 64)
		}

		if prefix.Contains(addr) {
			return &refusedError{addr: addr}
		}
	}

	return nil
}

func isPublic(addr netip.Addr) bool {
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || netguard.IsMetadata(addr) {
		return false
	}

	for _, prefix := range specialPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}

	return addr.Is4() || publicV6.Contains(addr)
}
