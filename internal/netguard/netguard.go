package netguard

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"syscall"
)

var (
	linkLocalV4Prefix = netip.MustParsePrefix("169.254.0.0/16")
	linkLocalV6Prefix = netip.MustParsePrefix("fe80::/10")
	nat64Prefix       = netip.MustParsePrefix("64:ff9b::/96")
	metadataAddrs     = []netip.Addr{
		netip.MustParseAddr("fd00:ec2::254"),
		netip.MustParseAddr("168.63.129.16"),
	}
)

// Control checks the resolved address immediately before a net.Dialer connects.
type Control func(ctx context.Context, network, address string, conn syscall.RawConn) error

// Check applies refuse to the address actually dialled, including redirects and new DNS answers.
func Check(refuse func(addr netip.Addr) error) Control {
	return func(_ context.Context, _, address string, _ syscall.RawConn) error {
		target, err := netip.ParseAddrPort(address)
		if err != nil {
			return fmt.Errorf("parse dial address %q: %w", address, err)
		}

		return refuse(Normalize(target.Addr()))
	}
}

// Normalize strips zones, unwraps the well-known NAT64 prefix and unmaps IPv4-in-IPv6.
func Normalize(addr netip.Addr) netip.Addr {
	addr = addr.WithZone("")

	if nat64Prefix.Contains(addr) {
		b := addr.As16()
		addr = netip.AddrFrom4([4]byte(b[12:16]))
	}

	return addr.Unmap()
}

// IsMetadata reports a normalized link-local or metadata address.
func IsMetadata(addr netip.Addr) bool {
	return slices.Contains(metadataAddrs, addr) || linkLocalV4Prefix.Contains(addr) || linkLocalV6Prefix.Contains(addr)
}
