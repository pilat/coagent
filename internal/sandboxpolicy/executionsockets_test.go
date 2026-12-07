package sandboxpolicy

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompile_ExecutionSocketMasksFollowTheHostDefault(t *testing.T) {
	f := newFixture(t)
	operatorDir := t.TempDir()

	policy, err := Compile(Request{
		ProjectRoot: f.project, WorkDir: f.project, GlobalRules: []Rule{{Deny: operatorDir}},
	})
	require.NoError(t, err)

	masks := executionSocketMasks()
	require.Len(t, policy.Entries, 1+len(masks)+2)
	for i, mask := range masks {
		entry := policy.Entries[1+i]
		assert.Equal(t, mask.Path, entry.Path)
		assert.Equal(t, ActionDeny, entry.Action)
		assert.True(t, entry.Optional)
	}

	assert.Equal(t, operatorDir, policy.Entries[1+len(masks)].Path, "operator rules come after the masks")
	for _, hidden := range []string{
		"/run/user/1000/bus", "/tmp/.X11-unix/X0", "/run/libvirt/libvirt-sock", "/var/lib/incus/unix.socket",
		"/var/snap/lxd/common/lxd/unix.socket", "/var/snap/multipass/common/multipass_socket",
		tmuxSocketDir() + "/default", "/run/screens/S-x/1.pts",
		filepath.Join(f.home, ".screen", "1.pts"),
	} {
		assert.False(t, policy.AllowsRead(hidden), hidden)
	}

	assert.True(t, policy.AllowsRead("/tmp/tmux-0-other/default"))
	assert.True(t, policy.AllowsRead("/run/systemd/resolve/stub-resolv.conf"))
	assert.True(t, policy.AllowsWrite(f.project))
}

func TestCompile_CreatesTheTmuxDirectorySoItsMaskIsPresent(t *testing.T) {
	f := newFixture(t)

	policy, err := Compile(Request{ProjectRoot: f.project, WorkDir: f.project})
	require.NoError(t, err)

	info, err := os.Lstat(tmuxSocketDir())
	require.NoError(t, err)
	assert.True(t, info.IsDir())

	found := false
	for _, entry := range policy.Entries {
		if entry.Path == tmuxSocketDir() {
			found = true
			assert.True(t, entry.Present, "a tmux server started later lands under the mask")
		}
	}

	assert.True(t, found, "the tmux directory is masked")
}

func TestCompile_OnlyARuleNamingAMaskedPathReopensIt(t *testing.T) {
	f := newFixture(t)
	agent := "/run/user/" + strconv.Itoa(os.Getuid()) + "/gnupg/S.gpg-agent.ssh"

	policy, err := Compile(Request{
		ProjectRoot: f.project, WorkDir: f.project,
		GlobalRules: []Rule{{Allow: "/"}, {Allow: "/tmp", Mode: ModeReadWrite}, {Allow: agent}},
	})
	require.NoError(t, err)

	assert.True(t, policy.AllowsRead(agent), "the exact rule reopens the agent socket")
	assert.False(t, policy.AllowsRead(filepath.Join(filepath.Dir(agent), "S.gpg-agent")))
	assert.False(t, policy.AllowsRead("/run/user/1000/bus"), "allow / does not reopen a mask")
	assert.False(t, policy.AllowsRead("/tmp/.X11-unix/X0"), "a writable /tmp does not reopen a mask")
	assert.True(t, policy.AllowsWrite("/tmp/scratch"))
	require.NoError(t, policy.ValidateMounts())
}

func TestCompile_ProjectRuleBroaderThanAMaskReassertsIt(t *testing.T) {
	f := newFixture(t)

	policy, err := Compile(Request{
		ProjectRoot: f.project, WorkDir: f.project,
		ProjectRules: []Rule{{Allow: "/run", Mode: ModeReadWrite}},
	})
	require.NoError(t, err)

	assert.True(t, policy.AllowsWrite("/run/lock"))
	assert.False(t, policy.AllowsRead("/run/user/1000/bus"))
	assert.True(t, policy.AllowsWrite(f.project))
}

func TestEntry_RefreshTreatsAnythingButADirectoryOrSocketAsAbsent(t *testing.T) {
	dir := t.TempDir()
	socket := filepath.Join(dir, "s")
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(dir, link))
	file := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	for path, want := range map[string]Entry{
		dir:                          {Kind: KindDir, Present: true},
		socket:                       {Kind: KindSocket, Present: true},
		link:                         {Kind: KindDir},
		file:                         {Kind: KindDir},
		filepath.Join(dir, "absent"): {Kind: KindDir},
	} {
		refreshed, err := Entry{Path: path, Action: ActionDeny, Optional: true}.Refresh()
		require.NoError(t, err, path)
		assert.Equal(t, want.Kind, refreshed.Kind, path)
		assert.Equal(t, want.Present, refreshed.Present, path)
	}
}

func TestValidateMounts_AbsentExecutionSocketMaskMasksNothing(t *testing.T) {
	dir := t.TempDir()
	root := Entry{Path: "/", Action: ActionAllow, Mode: ModeReadOnly, Kind: KindDir, Present: true}
	grant := Entry{Path: dir, Action: ActionAllow, Mode: ModeReadWrite, Kind: KindDir, Present: true}
	mask := Entry{Path: filepath.Join(dir, ".X11-unix"), Action: ActionDeny, Optional: true}

	require.NoError(t, Policy{Entries: []Entry{root, mask}}.ValidateMounts())

	carveOut := Entry{Path: filepath.Join(mask.Path, "X9"), Action: ActionAllow, Mode: ModeReadOnly, Kind: KindDir}
	err := Policy{Entries: []Entry{root, grant, mask, carveOut}}.ValidateMounts()
	require.ErrorContains(t, err, "does not exist beneath a writable grant",
		"an absent mask cannot stand between a writable grant and a missing read-only carve-out")
}
