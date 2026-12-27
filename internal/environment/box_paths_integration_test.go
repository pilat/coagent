//go:build integration && linux

package environment

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoxEngine_AutomaticMountsAreReserved(t *testing.T) {
	f := newEngineFixture(t)
	a := f.start(t, "sleep 300")
	points, err := readMountPoints(f.box.pid)
	require.NoError(t, err)
	own := map[string]bool{"/": true, filepath.Dir(f.box.home): true}
	for _, mount := range f.box.mounts {
		own[mount.target] = true
	}
	seen := make(map[string]bool)
	for _, point := range points {
		if own[point.target] {
			continue
		}
		t.Logf("automatic mount: %s", point.target)
		covered := false
		for _, path := range boxPaths {
			if point.target == path.name || path.tree && inside(path.name, point.target) {
				covered = true
				break
			}
		}
		assert.True(t, covered, "automatic mount %s is not reserved", point.target)
		if point.target == "/sbin/docker-init" {
			point.target = "/usr/sbin/docker-init"
		}
		seen[point.target] = true
	}
	for _, path := range []string{
		"/proc", "/sys", "/dev", "/etc/hosts", "/etc/hostname",
		"/etc/resolv.conf", "/usr/sbin/docker-init",
	} {
		assert.True(t, seen[path], "automatic mount %s was not seen", path)
	}
	a.Kill()
	engineDone(t, a)
}

func TestBoxEngine_SudoRefusesUnsupportedOptions(t *testing.T) {
	f := newEngineFixture(t)
	a := f.start(t, "sleep 300")
	for _, options := range []string{"-u nobody id", "-i id", "-- -u nobody id", "-- -i id"} {
		t.Run(options, func(t *testing.T) {
			result := f.shell(
				t,
				"sudo "+options+" > /tmp/sudo-error 2>&1; code=$?; cat /tmp/sudo-error; test $code -ne 0",
			)
			if !strings.HasPrefix(options, "--") {
				assert.Contains(t, result, "supports only")
			}
		})
	}
	assert.Equal(t, "0", f.shell(t, "sudo -n id -u"))
	assert.Equal(t, "0", f.shell(t, "sudo -- id -u"))
	a.Kill()
	engineDone(t, a)
}
