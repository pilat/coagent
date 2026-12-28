package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/localapi"
)

// webHome isolates HOME and returns the coagent home inside it.
func webHome(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)

	return filepath.Join(home, coagenthome.DirName)
}

func freeLoopback(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	return address
}

func readWebClient(t *testing.T, dir string) (string, config.APIClientEntry) {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(dir, coagenthome.ConfigFileName))
	require.NoError(t, err)

	cfg, err := config.ParseAndResolve(data, nil)
	require.NoError(t, err)

	for _, c := range cfg.API.Clients {
		if c.ID == webClientID {
			return cfg.API.Listen, c
		}
	}

	require.FailNow(t, "no web client in config.yaml")

	return "", config.APIClientEntry{}
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, want, info.Mode().Perm(), path)
}

func TestPrepareWeb_FreshHomeWritesConfigTokenAndMarker(t *testing.T) {
	dir := webHome(t)
	listen := freeLoopback(t)

	link, apply, err := prepareWeb(context.Background(), listen, false)
	require.NoError(t, err)
	assert.True(t, apply)
	assert.Equal(t, listen, link.listen)
	assert.Regexp(t, `^coagent_[A-Za-z0-9_-]{43}$`, link.token)

	gotListen, web := readWebClient(t, dir)
	assert.Equal(t, listen, gotListen)
	assert.Equal(t, config.APIRoleOperator, web.Role)
	assert.Equal(t, localapi.TokenHash(link.token), web.TokenSHA256)

	tokenFile := filepath.Join(dir, coagenthome.WebDirName, coagenthome.WebTokenFileName)
	data, err := os.ReadFile(tokenFile)
	require.NoError(t, err)
	assert.Equal(t, link.token+"\n", string(data))
	assertMode(t, tokenFile, 0o600)
	assertMode(t, filepath.Dir(tokenFile), 0o700)
	assertMode(t, filepath.Join(dir, coagenthome.ConfigFileName), 0o600)
	assertMode(t, dir, 0o700)
	assert.FileExists(t, filepath.Join(dir, coagenthome.PendingApplyFileName), "the edit went through Commit")
}

// A rerun reuses the token and edits nothing; it still asks for a restart while
// the marker of an unapplied edit remains.
func TestPrepareWeb_RerunReusesTokenAndLeavesConfigAlone(t *testing.T) {
	dir := webHome(t)
	first, _, err := prepareWeb(context.Background(), freeLoopback(t), false)
	require.NoError(t, err)

	configPath := filepath.Join(dir, coagenthome.ConfigFileName)
	before, err := os.ReadFile(configPath)
	require.NoError(t, err)

	again, apply, err := prepareWeb(context.Background(), freeLoopback(t), false)
	require.NoError(t, err)
	assert.True(t, apply, "the unapplied edit's marker still asks for a restart")
	assert.Equal(t, first, again)

	require.NoError(t, os.Remove(filepath.Join(dir, coagenthome.PendingApplyFileName)))

	again, apply, err = prepareWeb(context.Background(), freeLoopback(t), false)
	require.NoError(t, err)
	assert.False(t, apply)
	assert.Equal(t, first, again)

	after, err := os.ReadFile(configPath)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
}

func TestPrepareWeb_NewTokenRotatesAndBacksUp(t *testing.T) {
	dir := webHome(t)
	first, _, err := prepareWeb(context.Background(), freeLoopback(t), false)
	require.NoError(t, err)

	rotated, apply, err := prepareWeb(context.Background(), freeLoopback(t), true)
	require.NoError(t, err)
	assert.True(t, apply)
	assert.False(t, rotated.replaced, "the operator asked for it")
	assert.NotEqual(t, first.token, rotated.token)
	assert.Equal(t, first.listen, rotated.listen, "an existing listen is kept")

	_, web := readWebClient(t, dir)
	assert.Equal(t, localapi.TokenHash(rotated.token), web.TokenSHA256)

	backups, err := filepath.Glob(filepath.Join(dir, coagenthome.ConfigFileName+".bak.*"))
	require.NoError(t, err)
	assert.NotEmpty(t, backups)
}

func TestPrepareWeb_MissingOrMismatchedTokenFileRotates(t *testing.T) {
	dir := webHome(t)
	first, _, err := prepareWeb(context.Background(), freeLoopback(t), false)
	require.NoError(t, err)
	assert.False(t, first.replaced)

	tokenFile := filepath.Join(dir, coagenthome.WebDirName, coagenthome.WebTokenFileName)
	require.NoError(t, os.Remove(tokenFile))

	second, apply, err := prepareWeb(context.Background(), freeLoopback(t), false)
	require.NoError(t, err)
	assert.True(t, apply)
	assert.True(t, second.replaced, "the output says the existing client's token changed")
	assert.NotEqual(t, first.token, second.token)

	require.NoError(t, os.WriteFile(tokenFile, []byte("coagent_stale\n"), 0o644))

	third, apply, err := prepareWeb(context.Background(), freeLoopback(t), false)
	require.NoError(t, err)
	assert.True(t, apply)
	assert.True(t, third.replaced)
	assert.NotEqual(t, second.token, third.token)
	assertMode(t, tokenFile, 0o600)
}

// A token an earlier build kept at ~/.coagent/web.token moves into the private directory (0700) and stays valid.
func TestPrepareWeb_MovesATokenFromTheEarlierPath(t *testing.T) {
	dir := webHome(t)
	first, _, err := prepareWeb(context.Background(), freeLoopback(t), false)
	require.NoError(t, err)

	tokenFile := filepath.Join(dir, coagenthome.WebDirName, coagenthome.WebTokenFileName)
	legacy := filepath.Join(dir, "web.token")
	require.NoError(t, os.Rename(tokenFile, legacy))
	before, err := os.Stat(legacy)
	require.NoError(t, err)

	again, _, err := prepareWeb(context.Background(), freeLoopback(t), false)
	require.NoError(t, err)
	assert.Equal(t, first.token, again.token, "the moved token is reused, not rotated")
	assert.False(t, again.replaced)
	assert.NoFileExists(t, legacy)

	after, err := os.Stat(tokenFile)
	require.NoError(t, err)
	assert.True(t, os.SameFile(before, after), "moved by rename")
	assertMode(t, tokenFile, 0o600)
}

func TestPrepareWeb_RefusesADanglingConfigLinkBeforeTheToken(t *testing.T) {
	dir := webHome(t)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	configPath := filepath.Join(dir, coagenthome.ConfigFileName)
	require.NoError(t, os.Symlink(filepath.Join(t.TempDir(), "gone.yaml"), configPath))

	_, _, err := prepareWeb(context.Background(), freeLoopback(t), false)
	require.ErrorContains(t, err, "resolve config symlink")

	assert.NoFileExists(t, filepath.Join(dir, coagenthome.WebDirName, coagenthome.WebTokenFileName))
	assert.NoFileExists(t, filepath.Join(dir, coagenthome.PendingApplyFileName))
	backups, err := filepath.Glob(configPath + ".bak.*")
	require.NoError(t, err)
	assert.Empty(t, backups)
}

func TestPrepareWeb_KeepsAnotherLoopbackListenWithoutProbing(t *testing.T) {
	dir := webHome(t)
	held, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = held.Close() })

	preset := "api:\n  listen: 127.0.0.2:7999\n  clients:\n    - id: other\n      role: operator\n" +
		"      token_sha256: " + localapi.TokenHash("other") + "\n"
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, coagenthome.ConfigFileName), []byte(preset), 0o600))

	link, apply, err := prepareWeb(context.Background(), held.Addr().String(), false)
	require.NoError(t, err)
	assert.True(t, apply)
	assert.Equal(t, "127.0.0.2:7999", link.listen)

	listen, _ := readWebClient(t, dir)
	assert.Equal(t, "127.0.0.2:7999", listen)
}

func TestPrepareWeb_RefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		config  string
		holdDef bool
		want    string
	}{
		{
			name: "web client with role app",
			config: "api:\n  clients:\n    - id: web\n      role: app\n      token_sha256: " +
				localapi.TokenHash("app") + "\n",
			want: `role "app"`,
		},
		{name: "default address in use", holdDef: true, want: "set api.listen"},
		{name: "malformed yaml", config: "api: [unclosed\n", want: "parsing config file"},
		{name: "semantic error", config: "providers:\n  p:\n    driver: nope\n", want: "unknown driver"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := webHome(t)
			configPath := filepath.Join(dir, coagenthome.ConfigFileName)

			if tt.config != "" {
				require.NoError(t, os.MkdirAll(dir, 0o700))
				require.NoError(t, os.WriteFile(configPath, []byte(tt.config), 0o600))
			}

			listen := freeLoopback(t)
			if tt.holdDef {
				held, err := net.Listen("tcp", listen)
				require.NoError(t, err)
				t.Cleanup(func() { _ = held.Close() })
			}

			_, _, err := prepareWeb(context.Background(), listen, false)
			require.ErrorContains(t, err, tt.want)

			assert.NoFileExists(t, filepath.Join(dir, coagenthome.WebDirName, coagenthome.WebTokenFileName))
			assert.NoFileExists(t, filepath.Join(dir, coagenthome.PendingApplyFileName))

			if tt.config == "" {
				assert.NoFileExists(t, configPath)
				return
			}

			data, err := os.ReadFile(configPath)
			require.NoError(t, err)
			assert.Equal(t, tt.config, string(data))
		})
	}
}

func TestNextWebStep(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                     string
		apply, installed, active bool
		want                     webStep
	}{
		{name: "installed, edited", apply: true, installed: true, active: true, want: webRestart},
		{name: "installed, stopped", installed: true, want: webRestart},
		{name: "installed, unchanged", installed: true, active: true, want: webOpen},
		{name: "no service, edited", apply: true, want: webNoService},
		{name: "no service, unchanged", want: webNoService},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, nextWebStep(tt.apply, tt.installed, tt.active))
		})
	}
}

func TestWebLinkURL(t *testing.T) {
	t.Parallel()

	v4 := webLink{listen: "127.0.0.1:7878", token: "coagent_x"}
	v6 := webLink{listen: "[::1]:7878", token: "coagent_x"}

	assert.Equal(t, "http://127.0.0.1:7878/#token=coagent_x", v4.url())
	assert.Equal(t, "http://[::1]:7878/#token=coagent_x", v6.url())
}

func TestRunWeb_RefusesRootAndBadArguments(t *testing.T) {
	dir := webHome(t)

	assert.Equal(t, exitError, runWeb(context.Background(), []string{"--frobnicate"}))
	assert.Equal(t, exitError, runWeb(context.Background(), []string{"--new-token", "extra"}))

	original := geteuid
	geteuid = func() int { return 0 }

	t.Cleanup(func() { geteuid = original })

	assert.Equal(t, exitError, runWeb(context.Background(), nil))
	assert.NoDirExists(t, dir, "root writes nothing into the home it resolved")
}
