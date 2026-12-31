package environment

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
)

// Below the ports that Linux gives out by itself.
const (
	firstRelayPort = 20000
	relayPorts     = 10000
)

func (b *box) createArgs(mounts []boxMount) ([]string, error) {
	groups, err := boxGroupArgs()
	if err != nil {
		return nil, err
	}

	args := []string{
		"--init",
		"--label=" + boxHomeLabel + "=" + b.home,
		"--user=0:0",
		"--network=none",
		"--memory=" + boxMemory,
		"--memory-swap=" + boxMemory,
		"--pids-limit=" + boxProcesses,
		"--cap-drop=ALL",
		"--env=HOME=" + filepath.Dir(b.home),
		"--env=LANG=C.UTF-8",
		// The repository's worktrees elsewhere on the host look deleted to git in the box.
		"--env=GIT_CONFIG_COUNT=1",
		"--env=GIT_CONFIG_KEY_0=gc.worktreePruneExpire",
		"--env=GIT_CONFIG_VALUE_0=never",
		"--entrypoint=sleep",
		dockerMount("type=volume", "src="+b.volume, "dst="+filepath.Dir(b.home)),
	}

	for _, capability := range boxCapabilities {
		args = append(args, "--cap-add="+capability)
	}

	args = append(args, groups...)

	// A server with a TZ of its own has a named zone; any other reads the copied /etc/localtime.
	if zone := time.Local.String(); zone != "Local" {
		args = append(args, "--env=TZ="+zone)
	}

	for _, name := range config.BoxProxyEnvironment {
		args = append(args, "--env="+name+"=", "--env="+strings.ToLower(name)+"=")
	}

	return append(args, boxMountArgs(mounts)...), nil
}

func (b *box) entryCommand(mode, mark, relay string, virtualKeys map[string]string) []string {
	args := []string{
		"exec", "--interactive",
		"--user=" + strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid()),
	}

	// The box's own variables come last and win.
	for _, name := range slices.Sorted(maps.Keys(virtualKeys)) {
		args = append(args, "--env="+name+"="+virtualKeys[name])
	}

	args = append(args,
		"--env="+treeMark+"="+mark,
		"--env=GIT_CONFIG_SYSTEM="+filepath.Join(boxRuntimeDir, coagenthome.BoxGitConfigFileName),
	)

	if b.trust {
		args = append(args, trustArgs()...)
	}

	args = append(args, egressArgs(relay)...)

	args = append(args, b.containerID, filepath.Join(boxRuntimeDir, runtimeImage), mode)

	if mode == AgentMode {
		args = append(args, filepath.Join(boxRuntimeDir, coagenthome.AgentSocketFileName))
	}

	return append(args, filepath.Join(boxRuntimeDir, coagenthome.EgressSocketFileName), relay)
}

// trustArgs name what the start of the box prepared. Without the bundle no client accepts a listed host.
func trustArgs() []string {
	return []string{
		"--env=SSL_CERT_FILE=" + coagenthome.BoxTrustBundlePath,
		"--env=CURL_CA_BUNDLE=" + coagenthome.BoxTrustBundlePath,
		"--env=REQUESTS_CA_BUNDLE=" + coagenthome.BoxTrustBundlePath,
		"--env=NODE_EXTRA_CA_CERTS=" + filepath.Join(boxRuntimeDir, coagenthome.EgressCertificateFileName),
	}
}

// egressArgs name the relay to the programs of a tree; what listens in the box itself is reached directly.
func egressArgs(relay string) []string {
	const direct = "localhost,127.0.0.1,::1"

	proxy := "http://" + relay

	return []string{
		"--env=HTTP_PROXY=" + proxy,
		"--env=http_proxy=" + proxy,
		"--env=HTTPS_PROXY=" + proxy,
		"--env=https_proxy=" + proxy,
		"--env=NO_PROXY=" + direct,
		"--env=no_proxy=" + direct,
		"--env=NODE_USE_ENV_PROXY=1",
	}
}

// relayAddress is random, so that a port a program already took is not picked again at the next try.
func relayAddress() string {
	var raw [2]byte

	// Read terminates the process on entropy failure.
	_, _ = rand.Read(raw[:])
	port := firstRelayPort + int(binary.BigEndian.Uint16(raw[:]))%relayPorts

	return net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
}

func boxGroupArgs() ([]string, error) {
	groups, err := os.Getgroups()
	if err != nil {
		return nil, fmt.Errorf("read operator groups: %w", err)
	}

	slices.Sort(groups)

	args := make([]string, len(groups))
	for i, group := range groups {
		args[i] = "--group-add=" + strconv.Itoa(group)
	}

	return args, nil
}

func boxMountArgs(mounts []boxMount) []string {
	args := make([]string, 0, len(mounts))
	for _, mount := range mounts {
		fields := []string{"type=bind", "src=" + mount.source, "dst=" + mount.target}
		if mount.readOnly {
			fields = append(fields, "readonly")
		}

		args = append(args, dockerMount(fields...))
	}

	return args
}
