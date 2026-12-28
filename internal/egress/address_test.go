package egress

import (
	"net"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/netguard"
)

func TestRefusePrivate_Addresses(t *testing.T) {
	t.Parallel()
	for _, address := range []string{
		"0.0.0.0", "0.1.2.3", "127.0.0.1", "127.0.0.2", "10.0.0.1", "172.16.0.1",
		"192.168.1.10", "169.254.1.1", "169.254.169.254", "168.63.129.16",
		"100.64.0.1", "100.127.255.255", "192.0.0.9", "192.0.2.1", "192.88.99.1", "198.18.0.1",
		"198.19.255.255", "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "255.255.255.255",
		"::", "::1", "fd00::1", "fd00:ec2::254", "fe80::1", "fe80::1%eth0", "ff02::1",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254",
		"64:ff9b::7f00:1", "64:ff9b::a9fe:a9fe", "64:ff9b::c0a8:101", "64:ff9b:1::1",
		"2002:7f00:1::1", "2001::1", "2001:db8::1", "3fff::1", "::127.0.0.1",
	} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()
			err := refusePrivate(netguard.Normalize(netip.MustParseAddr(address)))
			require.Error(t, err)
			assert.ErrorAs(t, err, new(*refusedError))
		})
	}
	for _, address := range []string{"93.184.216.34", "8.8.8.8", "2606:4700:4700::1111", "2001:4860:4860::8888"} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()
			require.NoError(t, refusePrivate(netip.MustParseAddr(address)))
		})
	}
}

func TestRefuseAttached_CoversThePublicNetworkOfTheServer(t *testing.T) {
	t.Parallel()
	var networks []net.Addr
	for _, cidr := range []string{"93.184.216.34/24", "2606:4700:4700::1111/64"} {
		ip, network, err := net.ParseCIDR(cidr)
		require.NoError(t, err)
		network.IP = ip
		networks = append(networks, network)
	}
	for _, address := range []string{"93.184.216.34", "93.184.216.99", "2606:4700:4700::1111", "2606:4700:4700::2222"} {
		require.Error(t, refuseAttached(netip.MustParseAddr(address), networks))
	}
	for _, address := range []string{"93.184.217.1", "2606:4700:4701::1"} {
		require.NoError(t, refuseAttached(netip.MustParseAddr(address), networks))
	}
	require.Error(t, refuseAttached(netip.MustParseAddr("8.8.8.8"), []net.Addr{&net.UnixAddr{Name: "unreadable"}}))
}

func TestRefusePrivate_CoversEveryOwnAddress(t *testing.T) {
	t.Parallel()
	networks, err := net.InterfaceAddrs()
	require.NoError(t, err)
	require.NotEmpty(t, networks)
	for _, network := range networks {
		prefix, err := netip.ParsePrefix(network.String())
		require.NoError(t, err)
		assert.Error(t, refusePrivate(netguard.Normalize(prefix.Addr())), network.String())
	}
}

func TestRefuseAttached_CoversIPv6HostPrefixes(t *testing.T) {
	for _, cidr := range []string{"2606:4700:4700::1111/128", "2606:4700:4700::1111/126"} {
		t.Run(cidr, func(t *testing.T) {
			t.Parallel()
			ip, network, err := net.ParseCIDR(cidr)
			require.NoError(t, err)
			network.IP = ip
			networks := []net.Addr{network}
			require.Error(t, refuseAttached(netip.MustParseAddr("2606:4700:4700::2222"), networks))
			require.NoError(t, refuseAttached(netip.MustParseAddr("2606:4700:4700:1::1"), networks))
		})
	}
}

func TestRefuseAttached_PreservesIPv4HostPrefix(t *testing.T) {
	t.Parallel()
	ip, network, err := net.ParseCIDR("93.184.216.34/32")
	require.NoError(t, err)
	network.IP = ip
	networks := []net.Addr{network}
	require.Error(t, refuseAttached(netip.MustParseAddr("93.184.216.34"), networks))
	require.NoError(t, refuseAttached(netip.MustParseAddr("93.184.216.35"), networks))
}
