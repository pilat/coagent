package boxssh

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/pilat/coagent/internal/coagenthome"
)

// ConnectMode is the private process mode that a box's ssh uses as its ProxyCommand. Its arguments are the address of
// the proxy, a name and a port.
const ConnectMode = "__coagent_ssh"

// hostKeyAlias is the one name under which boxes know the server's key, whatever machine they ask for.
const hostKeyAlias = "coagent"

// The shell that ssh starts for a ProxyCommand fills in the address, which each tree has its own of.
const boxHostConfig = `Host %[1]s
	User %[2]s
	Port %[3]s
	HostKeyAlias %[4]s
	UserKnownHostsFile %[5]s
	StrictHostKeyChecking yes
	ProxyCommand %[6]s %[7]s "$HTTP_PROXY" %[1]s %%p
`

// BoxFiles returns, by name, what the ssh of boxes reads; nothing when there is no name to use. None of it is secret.
func (s *Server) BoxFiles() map[string][]byte {
	if len(s.accounts) == 0 {
		return nil
	}

	knownHosts := filepath.Join(coagenthome.BoxRuntimeDir, coagenthome.BoxKnownHostsFileName)
	executable := filepath.Join(coagenthome.BoxRuntimeDir, coagenthome.BoxExecutableFileName)

	var config strings.Builder

	for _, name := range slices.Sorted(maps.Keys(s.accounts)) {
		known := s.accounts[name]
		fmt.Fprintf(&config, boxHostConfig,
			name, known.user, known.port, hostKeyAlias, knownHosts, executable, ConnectMode)
	}

	hostKey := ssh.MarshalAuthorizedKey(s.hostKey.PublicKey())

	return map[string][]byte{
		coagenthome.BoxSSHConfigFileName:  []byte(config.String()),
		coagenthome.BoxKnownHostsFileName: append([]byte(hostKeyAlias+" "), hostKey...),
	}
}
