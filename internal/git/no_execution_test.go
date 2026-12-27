//go:build integration

package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_CloneRunsNoTemplateHook(t *testing.T) {
	isolatedGitConfig(t)
	source := newTestRepo(t)
	createFile(t, source, "content", "original")
	commitAll(t, source, "initial")
	template := t.TempDir()
	hooks := filepath.Join(template, "hooks")
	require.NoError(t, os.Mkdir(hooks, 0o755))
	markers := t.TempDir()
	plantGitHooks(t, hooks, markers)
	t.Setenv("GIT_TEMPLATE_DIR", template)
	clone := filepath.Join(t.TempDir(), "clone")

	require.NoError(t, New().Clone(context.Background(), "file://"+source, clone))
	assert.FileExists(t, filepath.Join(clone, ".git", "hooks", "post-checkout"))
	entries, err := os.ReadDir(markers)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestClient_PullRunsNoHookOrFsmonitorAnExistingCloneNames(t *testing.T) {
	for _, customHooks := range []bool{false, true} {
		t.Run(map[bool]string{false: "git hooks", true: "core.hooksPath"}[customHooks], func(t *testing.T) {
			isolatedGitConfig(t)
			source := newTestRepo(t)
			createFile(t, source, "content", "original")
			commitAll(t, source, "initial")
			clone := filepath.Join(t.TempDir(), "clone")
			client := New()
			require.NoError(t, client.Clone(context.Background(), "file://"+source, clone))
			createFile(t, source, "content", "updated")
			commitAll(t, source, "update")
			markers := t.TempDir()
			hooks := filepath.Join(clone, ".git", "hooks")
			if customHooks {
				hooks = t.TempDir()
				gitCmd(t, clone, "config", "core.hooksPath", hooks)
			}
			plantGitHooks(t, hooks, markers)
			monitor := filepath.Join(t.TempDir(), "fsmonitor")
			plantGitProgram(t, monitor, filepath.Join(markers, "fsmonitor"), `printf 'token\000'`)
			gitCmd(t, clone, "config", "core.fsmonitor", monitor)
			assertGitConfig(t, clone, "core.fsmonitor", monitor)
			if customHooks {
				assertGitConfig(t, clone, "core.hooksPath", hooks)
			}
			cmd := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-path", "hooks")
			cmd.Dir = clone
			chosenHooks, err := cmd.Output()
			require.NoError(t, err)
			resolvedHooks, err := filepath.EvalSymlinks(hooks)
			require.NoError(t, err)
			require.Equal(t, resolvedHooks+"\n", string(chosenHooks))
			shims := t.TempDir()
			falsePath := filepath.Join(shims, "false")
			plantGitProgram(t, falsePath, filepath.Join(markers, "false"), "exit 1")
			t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
			chosen, err := exec.LookPath("false")
			require.NoError(t, err)
			require.Equal(t, falsePath, chosen)

			require.NoError(t, client.Pull(context.Background(), clone))
			content, err := os.ReadFile(filepath.Join(clone, "content"))
			require.NoError(t, err)
			assert.Equal(t, "updated", string(content))
			entries, err := os.ReadDir(markers)
			require.NoError(t, err)
			assert.Empty(t, entries)
		})
	}
}

func TestClient_CloneRefusesAnExtAddressTheOperatorAllows(t *testing.T) {
	isolatedGitConfig(t)
	gitCmd(t, "", "config", "--global", "protocol.ext.allow", "always")
	assertGitConfig(t, "", "protocol.ext.allow", "always")
	marker := filepath.Join(t.TempDir(), "ext")
	program := filepath.Join(t.TempDir(), "transport")
	plantGitProgram(t, program, marker, "")

	err := New().Clone(context.Background(), "ext::"+program, filepath.Join(t.TempDir(), "clone"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "transport 'ext' not allowed")
	assert.NoFileExists(t, marker)
}

func TestClient_CloneReadsADashedAddressAsAnAddress(t *testing.T) {
	isolatedGitConfig(t)
	parent := t.TempDir()
	source := filepath.Join(parent, "-source")
	require.NoError(t, os.Mkdir(source, 0o755))
	initGitRepo(t, source)
	createFile(t, source, "content", "original")
	commitAll(t, source, "initial")
	clone := filepath.Join(parent, "clone")

	require.NoError(t, New().Clone(context.Background(), "-source", clone))
	content, err := os.ReadFile(filepath.Join(clone, "content"))
	require.NoError(t, err)
	assert.Equal(t, "original", string(content))
}

func TestMarketplaceClient_LeavesLFSOff(t *testing.T) {
	for _, process := range []bool{false, true} {
		t.Run(map[bool]string{false: "clean and smudge", true: "process"}[process], func(t *testing.T) {
			isolatedGitConfig(t)
			source := newTestRepo(t)
			createFile(t, source, ".gitattributes", "*.bin filter=lfs\n")
			createFile(t, source, "content.bin", "old pointer\n")
			commitAll(t, source, "initial")
			markers := t.TempDir()
			configureLFSStandins(t, markers, process)
			clone := filepath.Join(t.TempDir(), "clone")
			client := NewMarketplace()

			err := client.Clone(context.Background(), "file://"+source, clone)
			entries, readErr := os.ReadDir(markers)
			require.NoError(t, readErr)
			assert.Empty(t, entries)
			require.NoError(t, err)
			createFile(t, source, "content.bin", "new pointer\n")
			global := os.Getenv("GIT_CONFIG_GLOBAL")
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			commitAll(t, source, "update")
			t.Setenv("GIT_CONFIG_GLOBAL", global)
			file := filepath.Join(clone, "content.bin")
			old := time.Now().Add(-time.Hour)
			require.NoError(t, os.Chtimes(file, old, old))

			require.NoError(t, client.Pull(context.Background(), clone))
			content, err := os.ReadFile(file)
			require.NoError(t, err)
			assert.Equal(t, "new pointer\n", string(content))
			entries, err = os.ReadDir(markers)
			require.NoError(t, err)
			assert.Empty(t, entries)
		})
	}
}

func TestClient_KeepsLFSOutsideMarketplaces(t *testing.T) {
	isolatedGitConfig(t)
	source := newTestRepo(t)
	createFile(t, source, ".gitattributes", "*.bin filter=lfs\n")
	createFile(t, source, "content.bin", "pointer\n")
	commitAll(t, source, "initial")
	markers := t.TempDir()
	configureLFSStandins(t, markers, false)

	require.NoError(t, New().Clone(context.Background(), "file://"+source, filepath.Join(t.TempDir(), "clone")))
	assert.FileExists(t, filepath.Join(markers, "smudge"))
}

func TestClient_EveryCommandCarriesTheNoExecutionSettings(t *testing.T) {
	for _, noLFS := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "marketplace"}[noLFS], func(t *testing.T) {
			isolatedGitConfig(t)
			source := newTestRepo(t)
			createFile(t, source, "content", "original")
			commitAll(t, source, "initial")
			gitPath, err := exec.LookPath("git")
			require.NoError(t, err)
			runner := &hostRunner{git: gitPath}
			client := &client{runner: runner, noLFS: noLFS}
			clone := filepath.Join(t.TempDir(), "clone")

			require.NoError(t, client.Clone(context.Background(), "file://"+source, clone))
			require.NoError(t, client.Pull(context.Background(), clone))
			require.NoError(t, client.HealthCheck(context.Background(), clone))
			_, err = client.GetRemoteURL(context.Background(), clone)
			require.NoError(t, err)
			_, err = client.RepositoryState(context.Background(), clone)
			require.NoError(t, err)
			want := []string{
				"-c", "core.hooksPath=/dev/null",
				"-c", "core.fsmonitor=",
				"-c", "protocol.ext.allow=never",
				"-c", "submodule.recurse=false",
			}
			lfs := []string{
				"-c", "filter.lfs.process=",
				"-c", "filter.lfs.smudge=",
				"-c", "filter.lfs.required=false",
			}
			if noLFS {
				want = append(want, lfs...)
			}
			require.NotEmpty(t, runner.requests)
			for _, request := range runner.requests {
				require.GreaterOrEqual(t, len(request.Args), len(want))
				assert.Equal(t, want, request.Args[:len(want)])
				if !noLFS {
					for _, setting := range lfs {
						if setting != "-c" {
							assert.NotContains(t, request.Args, setting)
						}
					}
				}
			}
		})
	}
}

// Give Git its own home, global configuration and templates, even on LFS-equipped hosts.
func isolatedGitConfig(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	home := t.TempDir()
	global := filepath.Join(home, "gitconfig")
	require.NoError(t, os.WriteFile(global, nil, 0o600))
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_TEMPLATE_DIR", t.TempDir())
	// An empty protocol allowlist denies every transport; remove it instead.
	t.Setenv("GIT_ALLOW_PROTOCOL", "")
	require.NoError(t, os.Unsetenv("GIT_ALLOW_PROTOCOL"))
}

func plantGitProgram(t *testing.T, path, marker, tail string) {
	t.Helper()
	writeMarkerScript(t, path, marker, tail)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.NotZero(t, info.Mode().Perm()&0o111)
}

func plantGitHooks(t *testing.T, dir, markers string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	for _, hook := range []string{
		"post-checkout", "post-merge", "post-rewrite",
		"post-index-change", "reference-transaction", "pre-auto-gc",
	} {
		plantGitProgram(t, filepath.Join(dir, hook), filepath.Join(markers, hook), "")
	}
}

func assertGitConfig(t *testing.T, dir, key, want string) {
	t.Helper()
	scope := "--local"
	if dir == "" {
		scope = "--global"
	}
	cmd := exec.Command("git", "config", scope, "--get", key)
	cmd.Dir = dir
	output, err := cmd.Output()
	require.NoError(t, err)
	require.Equal(t, want+"\n", string(output))
}

func configureLFSStandins(t *testing.T, markers string, process bool) {
	t.Helper()
	programs := t.TempDir()
	for _, filter := range []string{"clean", "smudge", "process"} {
		if filter == "process" && !process {
			continue
		}
		program := filepath.Join(programs, filter)
		tail := "cat"
		if filter == "process" {
			tail = "exit 1"
		}
		plantGitProgram(t, program, filepath.Join(markers, filter), tail)
		gitCmd(t, "", "config", "--global", "filter.lfs."+filter, program)
		assertGitConfig(t, "", "filter.lfs."+filter, program)
	}
	gitCmd(t, "", "config", "--global", "filter.lfs.required", "true")
}
