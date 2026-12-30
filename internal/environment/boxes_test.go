package environment

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestPrepareBoxes_RenewsTheImageAndStopsWhatRuns(t *testing.T) {
	f := newBoxFixture(t)
	a := f.start(t, "sleep 300")
	boxStarted(t, a)
	image := filepath.Join(f.home, ".coagent", "runtime", "coagent")
	require.NoError(t, os.Rename(image, image+".old"))
	require.NoError(t, New(nil, nil).PrepareBoxes(t.Context()))
	boxDone(t, a)
	assert.FileExists(t, image)
	original, err := os.ReadFile("/proc/self/exe")
	require.NoError(t, err)
	current, err := os.ReadFile(image)
	require.NoError(t, err)
	assert.Equal(t, original, current)
	assert.NotZero(t, f.count(t, "stop"))
}

func TestPrepareBoxes_SurvivesAnUnreachableEngine(t *testing.T) {
	f := newBoxFixture(t)
	t.Setenv("PATH", t.TempDir())
	require.NoError(t, New(nil, nil).PrepareBoxes(t.Context()))
	assert.FileExists(t, filepath.Join(f.home, ".coagent", "runtime", "coagent"))
}

func TestPrepareBoxes_RemovesABoxWithoutItsFolder(t *testing.T) {
	f := newBoxFixture(t)
	require.NoError(t, os.WriteFile(filepath.Join(f.folder, "operator-file"), []byte("keep"), 0o600))
	f.enter(t)
	require.NoError(t, os.Rename(f.folder, f.folder+".old"))
	odd := filepath.Join(filepath.Dir(f.folder), "missing space ' quote\nnewline")
	seedBoxForCleanup(t, f, "odd-folder", odd, f.box.home)
	require.NoError(t, f.service.PrepareBoxes(t.Context()))
	for _, name := range []string{f.box.name, "odd-folder"} {
		assert.NoDirExists(t, filepath.Join(f.state, name))
		assert.NoFileExists(t, filepath.Join(f.state, "volumes", name))
		assert.Equal(t, [][]string{{"rm", "--force", name}, {"volume", "rm", name}}, boxRemovalCalls(t, f, name))
	}
	content, err := os.ReadFile(filepath.Join(f.folder+".old", "operator-file"))
	require.NoError(t, err)
	assert.Equal(t, "keep", string(content))
}

func TestPrepareBoxes_KeepsABoxUnlessItsFolderIsMissing(t *testing.T) {
	f := newBoxFixture(t)
	retained := retainedBoxFolders(t, filepath.Dir(f.folder))
	for name, folder := range retained {
		seedBoxForCleanup(t, f, name, folder, f.box.home)
	}
	seedBoxForCleanup(t, f, "foreign", filepath.Join(filepath.Dir(f.folder), "missing-foreign"), f.box.home+"-other")
	require.NoError(t, f.service.PrepareBoxes(t.Context()))
	for name := range retained {
		assert.DirExists(t, filepath.Join(f.state, name))
		assert.FileExists(t, filepath.Join(f.state, "volumes", name))
		assert.Empty(t, boxRemovalCalls(t, f, name))
	}
	assert.DirExists(t, filepath.Join(f.state, "foreign"))
	assert.FileExists(t, filepath.Join(f.state, "volumes", "foreign"))
	assert.Empty(t, boxRemovalCalls(t, f, "foreign"))
}

func TestPrepareBoxes_FinishesRemovalAfterAnEngineFailure(t *testing.T) {
	for _, failure := range []string{"rm", "volume-rm"} {
		t.Run(failure, func(t *testing.T) {
			f := newBoxFixture(t)
			require.NoError(t, os.WriteFile(filepath.Join(f.folder, "operator-file"), []byte("keep"), 0o600))
			f.enter(t)
			require.NoError(t, os.Rename(f.folder, f.folder+".old"))
			seedBoxForCleanup(t, f, "zz-other-orphan", filepath.Join(filepath.Dir(f.folder), "missing"), f.box.home)
			marker := f.marker(t, "fail-"+failure+"-"+f.box.name, "")
			require.NoError(t, f.service.PrepareBoxes(t.Context()))
			assert.FileExists(t, filepath.Join(f.state, "volumes", f.box.name))
			if failure == "rm" {
				assert.DirExists(t, filepath.Join(f.state, f.box.name))
				assert.Equal(t, [][]string{{"rm", "--force", f.box.name}}, boxRemovalCalls(t, f, f.box.name))
			} else {
				assert.NoDirExists(t, filepath.Join(f.state, f.box.name))
				assert.Equal(
					t,
					[][]string{{"rm", "--force", f.box.name}, {"volume", "rm", f.box.name}},
					boxRemovalCalls(t, f, f.box.name),
				)
			}
			assert.NoDirExists(t, filepath.Join(f.state, "zz-other-orphan"))
			assert.NoFileExists(t, filepath.Join(f.state, "volumes", "zz-other-orphan"))
			require.NoError(t, os.Rename(marker, marker+".cleared"))
			require.NoError(t, f.service.PrepareBoxes(t.Context()))
			assert.NoDirExists(t, filepath.Join(f.state, f.box.name))
			assert.NoFileExists(t, filepath.Join(f.state, "volumes", f.box.name))
			content, err := os.ReadFile(filepath.Join(f.folder+".old", "operator-file"))
			require.NoError(t, err)
			assert.Equal(t, "keep", string(content))
		})
	}
}

func TestBox_UsesTheConfiguredImageForNewContainers(t *testing.T) {
	f := newBoxFixture(t)
	f.service.cfg = &config.UnifiedConfig{Box: config.BoxConfig{Image: "example/image:first"}}
	f.service.boxes = make(map[boxKey]*box)
	var err error
	f.box, err = f.service.projectBox(f.ref())
	require.NoError(t, err)
	f.enter(t)
	created := f.calls(t, "create")
	require.Len(t, created, 1)
	assert.Equal(t, "example/image:first", created[0][len(created[0])-2])
	tool := filepath.Join(f.state, f.box.name, "installed-tool")
	require.NoError(t, os.WriteFile(tool, []byte("kept"), 0o600))
	require.NoError(t, f.box.leave(t.Context(), "", false))
	f.service.cfg.Box.Image = "example/image:second"
	f.service.boxes = make(map[boxKey]*box)
	f.box, err = f.service.projectBox(f.ref())
	require.NoError(t, err)
	f.enter(t)
	assert.Equal(t, 1, f.count(t, "create"))
	assert.FileExists(t, tool)
	assert.Equal(t, "example/image:second", f.box.image)
	ref := f.ref()
	ref.ProjectID++
	next, err := f.service.projectBox(ref)
	require.NoError(t, err)
	release, err := next.enter(t.Context())
	require.NoError(t, err)
	release()
	created = f.calls(t, "create")
	require.Len(t, created, 2)
	assert.Equal(t, "example/image:second", created[1][len(created[1])-2])
}

func seedBoxForCleanup(t *testing.T, f *boxFixture, name, folder, home string) {
	t.Helper()
	args := []string{"volume", "create", "--label", boxHomeLabel + "=" + home}
	if folder != "" {
		args = append(args, "--label", boxFolderLabel+"="+folder)
	}
	f.docker(t, append(args, name)...)
	f.docker(t, "create", "--name", name, "--label", boxHomeLabel+"="+home,
		"--label", boxShapeLabel+"=fixture", dockerMount("type=volume", "src="+name, "dst="+f.home),
		"fixture/image", "infinity")
}

func retainedBoxFolders(t *testing.T, base string) map[string]string {
	t.Helper()
	existing := filepath.Join(base, "existing")
	require.NoError(t, os.Mkdir(existing, 0o700))
	file := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(file, []byte("keep"), 0o600))
	loop := filepath.Join(base, "loop")
	require.NoError(t, os.Symlink(loop, loop))
	folders := map[string]string{
		"existing":      existing,
		"file":          file,
		"uninspectable": filepath.Join(loop, "project"),
		"unlabelled":    "",
		"relative":      "missing-project",
		"unclean":       base + "/missing/../other",
	}
	blocked := blockedBoxFolder(t, base)
	if _, err := os.Stat(blocked); os.IsPermission(err) {
		folders["permission"] = blocked
	}
	return folders
}

func blockedBoxFolder(t *testing.T, base string) string {
	t.Helper()
	blocked := filepath.Join(base, "blocked")
	folder := filepath.Join(blocked, "project")
	require.NoError(t, os.Mkdir(blocked, 0o700))
	require.NoError(t, os.Mkdir(folder, 0o700))
	directory, err := os.Open(blocked)
	require.NoError(t, err)
	require.NoError(t, os.Chmod(blocked, 0))
	t.Cleanup(func() {
		assert.NoError(t, directory.Chmod(0o700))
		assert.NoError(t, directory.Close())
	})
	return folder
}

func boxRemovalCalls(t *testing.T, f *boxFixture, name string) [][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.state, "calls"))
	require.NoError(t, err)
	var calls [][]string
	for line := range strings.Lines(string(data)) {
		if !strings.HasSuffix(line, "\n") {
			break
		}

		var args []string
		require.NoError(t, json.Unmarshal([]byte(line), &args))
		for i, argument := range args {
			if strings.HasPrefix(argument, "fixture-"+name+"-") {
				args[i] = name
			}
		}

		if !slices.Contains(args, name) {
			continue
		}
		if args[0] == "rm" || len(args) > 1 && args[0] == "volume" && args[1] == "rm" {
			calls = append(calls, args)
		}
	}
	return calls
}
