package netguard

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalize(t *testing.T) {
	for _, tc := range []struct {
		name string
		addr string
		want string
	}{
		{name: "strips zone", addr: "fe80::1%en0", want: "fe80::1"},
		{name: "unwraps nat64", addr: "64:ff9b::5db8:d822", want: "93.184.216.34"},
		{name: "unmaps 4-in-6", addr: "::ffff:127.0.0.1", want: "127.0.0.1"},
		{name: "leaves ula alone", addr: "fd00::1", want: "fd00::1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, netip.MustParseAddr(tc.want), Normalize(netip.MustParseAddr(tc.addr)))
		})
	}
}

func TestIsMetadata(t *testing.T) {
	for _, tc := range []struct {
		name string
		addr netip.Addr
		want bool
	}{
		{name: "ipv4 metadata", addr: netip.MustParseAddr("169.254.169.254"), want: true},
		{name: "ipv4 link-local", addr: netip.MustParseAddr("169.254.1.1"), want: true},
		{name: "ipv4 metadata mapped into ipv6", addr: netip.MustParseAddr("::ffff:169.254.169.254"), want: true},
		{name: "ipv6 link-local", addr: netip.MustParseAddr("fe80::1"), want: true},
		{name: "ipv6 link-local with literal zone", addr: netip.MustParseAddr("fe80::1%en0"), want: true},
		{name: "ipv6 link-local with attached zone", addr: netip.MustParseAddr("fe80::1").WithZone("eth0"), want: true},
		{name: "ipv6 metadata endpoint", addr: netip.MustParseAddr("fd00:ec2::254"), want: true},
		{name: "nat64-wrapped ipv4 metadata", addr: netip.MustParseAddr("64:ff9b::a9fe:a9fe"), want: true},
		{name: "machine agent", addr: netip.MustParseAddr("168.63.129.16"), want: true},
		{name: "mapped machine agent", addr: netip.MustParseAddr("::ffff:168.63.129.16"), want: true},
		{name: "nat64 machine agent", addr: netip.MustParseAddr("64:ff9b::a83f:8110"), want: true},
		{name: "ipv4 loopback", addr: netip.MustParseAddr("127.0.0.1")},
		{name: "ipv6 loopback", addr: netip.MustParseAddr("::1")},
		{name: "private 10/8", addr: netip.MustParseAddr("10.0.0.1")},
		{name: "private 192.168/16", addr: netip.MustParseAddr("192.168.1.10")},
		{name: "private 172.16/12", addr: netip.MustParseAddr("172.16.0.1")},
		{name: "cgnat", addr: netip.MustParseAddr("100.64.0.1")},
		{name: "ula that is not the metadata endpoint", addr: netip.MustParseAddr("fd00::1")},
		{name: "public ipv4", addr: netip.MustParseAddr("93.184.216.34")},
		{name: "nat64-wrapped public ipv4", addr: netip.MustParseAddr("64:ff9b::5db8:d822")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, IsMetadata(Normalize(tc.addr)))
		})
	}
}

func TestCheck(t *testing.T) {
	for _, tc := range []struct {
		name    string
		address string
		want    string
	}{
		{name: "ipv4 metadata", address: "169.254.169.254:80", want: "169.254.169.254"},
		{name: "zoned ipv6 link-local", address: "[fe80::1%en0]:80", want: "fe80::1"},
		{name: "loopback", address: "127.0.0.1:8080"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			control := Check(func(addr netip.Addr) error {
				if IsMetadata(addr) {
					return errors.New(addr.String())
				}
				return nil
			})
			err := control(context.Background(), "tcp4", tc.address, nil)
			if tc.want == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.want)
		})
	}
	called := false
	err := Check(func(netip.Addr) error {
		called = true
		return nil
	})(context.Background(), "tcp", "invalid", nil)
	require.ErrorContains(t, err, "parse dial address")
	assert.False(t, called)
}
